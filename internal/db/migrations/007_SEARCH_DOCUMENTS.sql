-- +goose Up
CREATE VIRTUAL TABLE search_documents USING fts5(
    title, body, repo, session_id UNINDEXED, event_ts UNINDEXED, exit_code UNINDEXED, tokenize='porter unicode61'
);

INSERT INTO search_documents(rowid, title, body, repo, session_id, event_ts, exit_code)
SELECT rowid, '', command, repo, session_id, timestamp, exit_code FROM commands;
INSERT INTO search_documents(rowid, title, body, repo, session_id, event_ts)
SELECT -m.rowid, m.title, m.summary, s.repo, m.session_id, m.created_at
FROM memories m JOIN sessions s ON s.id = m.session_id;

-- +goose StatementBegin
CREATE TRIGGER search_command_insert AFTER INSERT ON commands BEGIN
    INSERT INTO search_documents(rowid, body, repo, session_id, event_ts, exit_code)
    VALUES (new.rowid, new.command, new.repo, new.session_id, new.timestamp, new.exit_code);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_command_update AFTER UPDATE ON commands BEGIN
    UPDATE search_documents SET body=new.command, repo=new.repo, session_id=new.session_id, event_ts=new.timestamp, exit_code=new.exit_code WHERE rowid=old.rowid;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_command_delete AFTER DELETE ON commands BEGIN
    DELETE FROM search_documents WHERE rowid=old.rowid;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_memory_insert AFTER INSERT ON memories BEGIN
    INSERT INTO search_documents(rowid, title, body, repo, session_id, event_ts)
    SELECT -new.rowid, new.title, new.summary, repo, new.session_id, new.created_at FROM sessions WHERE id=new.session_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_memory_update AFTER UPDATE ON memories BEGIN
    UPDATE search_documents SET title=new.title, body=new.summary WHERE rowid=-old.rowid;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_memory_delete AFTER DELETE ON memories BEGIN
    DELETE FROM search_documents WHERE rowid=-old.rowid;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER search_command_insert;
DROP TRIGGER search_command_update;
DROP TRIGGER search_command_delete;
DROP TRIGGER search_memory_insert;
DROP TRIGGER search_memory_update;
DROP TRIGGER search_memory_delete;
DROP TABLE search_documents;
