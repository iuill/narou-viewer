CREATE TABLE documents (kind TEXT PRIMARY KEY, metadata BLOB NOT NULL) STRICT;
CREATE TABLE records (kind TEXT NOT NULL, ordinal INTEGER NOT NULL, payload BLOB NOT NULL,
    PRIMARY KEY (kind, ordinal)) STRICT, WITHOUT ROWID;
PRAGMA user_version=1;
