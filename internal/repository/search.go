package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"
)

type SearchHit struct {
	Session Session
	Memory  *Memory
	Command string
}

func (s *Store) Search(ctx context.Context, question string, related []string, limit int) ([]SearchHit, error) {
	start, end := int64(0), int64(0)
	if phrase := relativeDate.FindString(question); phrase != "" {
		now := time.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		begin, until := today, today.AddDate(0, 0, 1)
		switch strings.ToLower(phrase) {
		case "yesterday":
			begin, until = today.AddDate(0, 0, -1), today
		case "last week":
			until = today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
			begin = until.AddDate(0, 0, -7)
		}
		start, end = begin.UnixMilli(), until.UnixMilli()
		question = relativeDate.ReplaceAllString(question, " ")
	}
	failed := failedCommands.MatchString(question)
	question = failedCommands.ReplaceAllString(question, " ")
	query := questionQuery(question, related)
	source := "search_documents"
	var args []any
	if query != "" {
		source += "(?)"
		args = append(args, query)
	} else if end == 0 && !failed {
		return nil, nil
	}
	var filters []string
	if end != 0 {
		filters = append(filters, "event_ts >= ? AND event_ts < ?")
		args = append(args, start, end)
	}
	if failed {
		filters = append(filters, "exit_code != 0")
	}
	where := ""
	if len(filters) > 0 {
		where = " WHERE " + strings.Join(filters, " AND ")
	}
	rows, err := s.DB.QueryContext(ctx, `WITH matches AS (
    SELECT search_documents.session_id, search_documents.body, search_documents.rowid AS doc_id,
           rank AS score,
           row_number() OVER (PARTITION BY search_documents.session_id ORDER BY rank, search_documents.rowid DESC) AS position
    FROM `+source+where+`
)
SELECT sessions.id, sessions.repo, sessions.start_ts, sessions.end_ts, sessions.command_count, sessions.created_at, sessions.updated_at, memories.id AS memory_id, memories.title, memories.summary,
       memories.created_at AS memory_created_at, matches.body, matches.doc_id
FROM matches
JOIN sessions ON sessions.id = matches.session_id
LEFT JOIN memories ON memories.session_id = sessions.id
WHERE matches.position = 1
ORDER BY matches.score, sessions.end_ts DESC
LIMIT ?;`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []SearchHit
	for rows.Next() {
		var hit SearchHit
		sess := &hit.Session
		var id, title, summary sql.NullString
		var created sql.NullInt64
		var body string
		var docID int64
		if err := rows.Scan(&sess.ID, &sess.Repo, &sess.StartTs, &sess.EndTs, &sess.CommandCount, &sess.CreatedAt, &sess.UpdatedAt, &id, &title, &summary, &created, &body, &docID); err != nil {
			return nil, err
		}
		if id.Valid {
			hit.Memory = &Memory{ID: id.String, SessionID: sess.ID, Title: title, Summary: summary.String, CreatedAt: created.Int64}
		}
		if docID > 0 {
			hit.Command = body
		}
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

var relativeDate = regexp.MustCompile(`(?i)\b(yesterday|today|last week)\b`)
var failedCommands = regexp.MustCompile(`(?i)\b(failed commands?|commands? (?:that )?failed)\b`)

var questionWords = regexp.MustCompile(`[\pL\pN_]+`)
var filler = " a an the to for of with in on at by from that this these those me my i we our you how what when where which was were can could would did do does have had has it and or is are find show recall please command commands session sessions used use using ran run remember previously before "

var equivalents = map[string]string{
	"container": "docker podman", "containers": "docker podman",
	"kubernetes": "kubectl k8s", "pods": "kubectl", "postgres": "psql postgresql",
	"database": "db sqlite psql", "dependencies": "install tidy", "packages": "install",
	"branches": "branch checkout switch", "branch": "checkout switch", "undo": "revert reset restore",
	"disk": "du df", "space": "du df", "listening": "lsof ss netstat", "port": "lsof netstat",
	"archive": "tar zip", "extract": "tar unzip", "logs": "journalctl logs",
	"processes": "ps top", "directory": "cd pwd", "directories": "ls mkdir", "permissions": "chmod chown",
}

func questionQuery(question string, related []string) string {
	seen := map[string]bool{}
	var terms []string
	add := func(word string) {
		if !seen[word] && len(terms) < 64 {
			seen[word] = true
			terms = append(terms, `"`+word+`"*`)
		}
	}
	words := questionWords.FindAllString(strings.ToLower(question), 64)
	for _, word := range words {
		if strings.Contains(filler, " "+word+" ") && (len(words) > 1 || word != "find" && word != "show") {
			continue
		}
		add(word)
		for _, alt := range strings.Fields(equivalents[word]) {
			add(alt)
		}
	}
	for _, phrase := range related {
		for _, word := range questionWords.FindAllString(strings.ToLower(phrase), 8) {
			add(word)
		}
	}
	return strings.Join(terms, " OR ")
}
