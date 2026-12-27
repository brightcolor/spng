-- A host that moved to another address keeps its measurements; the graph marks the moment of the change.
CREATE TABLE address_changes (
    target_id INTEGER NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
    at        INTEGER NOT NULL, -- Unix time in milliseconds
    former    TEXT    NOT NULL,
    address   TEXT    NOT NULL,
    PRIMARY KEY (target_id, at)
) WITHOUT ROWID;
