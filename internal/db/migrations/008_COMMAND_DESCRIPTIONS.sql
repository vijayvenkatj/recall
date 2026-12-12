-- +goose Up
CREATE TABLE command_descriptions (
    command TEXT PRIMARY KEY,
    description TEXT NOT NULL
) WITHOUT ROWID;

CREATE INDEX idx_commands_command ON commands(command);

-- +goose StatementBegin
CREATE TRIGGER index_command_description AFTER INSERT ON command_descriptions BEGIN
    UPDATE search_documents SET title=new.description
    WHERE rowid IN (SELECT rowid FROM commands WHERE command=new.command);
END;
-- +goose StatementEnd

DROP TRIGGER search_command_insert;
DROP TRIGGER search_command_update;
-- +goose StatementBegin
CREATE TRIGGER search_command_insert AFTER INSERT ON commands BEGIN
    INSERT INTO search_documents(rowid, title, body, repo, session_id, event_ts, exit_code)
    VALUES (new.rowid, (SELECT description FROM command_descriptions WHERE command=new.command), new.command, new.repo, new.session_id, new.timestamp, new.exit_code);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER search_command_update AFTER UPDATE ON commands BEGIN
    UPDATE search_documents SET title=(SELECT description FROM command_descriptions WHERE command=new.command), body=new.command, repo=new.repo, session_id=new.session_id, event_ts=new.timestamp, exit_code=new.exit_code WHERE rowid=old.rowid;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER index_command_description;
UPDATE search_documents SET title=NULL WHERE rowid>0 AND title IS NOT NULL;
DROP TRIGGER search_command_insert;
DROP TRIGGER search_command_update;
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
DROP INDEX idx_commands_command;
DROP TABLE command_descriptions;
