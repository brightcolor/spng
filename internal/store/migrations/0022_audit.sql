-- Who signed in and who changed what: one row per action. subject names the thing (a setting, a host, a rule) and
-- detail says how it changed. Passwords, tokens and what was typed at a failed sign-in never stand here.
CREATE TABLE audit_events (
    id      INTEGER PRIMARY KEY,
    at      INTEGER NOT NULL, -- Unix time in milliseconds
    action  TEXT    NOT NULL, -- a fixed name such as setting_changed
    user    TEXT    NOT NULL, -- the account; empty when the name is unknown, "operator" for a command on the server
    client  TEXT    NOT NULL, -- the address the request came from; empty for a command
    subject TEXT    NOT NULL,
    detail  TEXT    NOT NULL
);
CREATE INDEX audit_events_at ON audit_events (at);
