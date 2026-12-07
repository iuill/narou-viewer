CREATE TABLE result_sets (
    kind TEXT PRIMARY KEY,
    novel_id TEXT NOT NULL,
    schema_version INTEGER NOT NULL,
    frontier TEXT,
    next_character_ordinal INTEGER NOT NULL
) STRICT;
CREATE TABLE character_records (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    character_id TEXT NOT NULL,
    first_episode TEXT NOT NULL,
    has_metrics INTEGER NOT NULL CHECK (has_metrics IN (0,1)),
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX character_records_by_id ON character_records(kind, character_id);
CREATE TABLE character_names (
    kind TEXT NOT NULL,
    owner INTEGER NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('canonical','preferred','full','full_history','alias')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    lookup_name TEXT NOT NULL,
    PRIMARY KEY (kind, owner, role, ordinal),
    FOREIGN KEY (kind, owner) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX character_names_lookup ON character_names(kind, lookup_name, owner);
CREATE TABLE character_versions (
    kind TEXT NOT NULL,
    owner INTEGER NOT NULL,
    field TEXT NOT NULL CHECK (field IN ('appearance','personality','summary','gender','gender_history')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (kind, owner, ordinal),
    FOREIGN KEY (kind, owner) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE TABLE character_mentions (
    kind TEXT NOT NULL,
    owner INTEGER NOT NULL,
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    count INTEGER NOT NULL,
    PRIMARY KEY (kind, owner, ordinal),
    FOREIGN KEY (kind, owner) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE TABLE character_merges (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    source_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    episode_id TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE TABLE retired_characters (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    character_id TEXT NOT NULL,
    merged_into TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE TABLE unresolved_mentions (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    mention TEXT NOT NULL,
    episode_id TEXT NOT NULL,
    reason TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE TABLE unresolved_candidates (
    kind TEXT NOT NULL,
    owner INTEGER NOT NULL,
    ordinal INTEGER NOT NULL,
    character_id TEXT NOT NULL,
    PRIMARY KEY (kind, owner, ordinal),
    FOREIGN KEY (kind, owner) REFERENCES unresolved_mentions(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE TABLE extracted_episodes (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    content_etag TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE TABLE terms (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    name TEXT NOT NULL,
    lookup_name TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal),
    UNIQUE (kind, name)
) STRICT, WITHOUT ROWID;
CREATE INDEX terms_lookup ON terms(kind, lookup_name, ordinal);
CREATE TABLE term_versions (
    kind TEXT NOT NULL,
    term_ordinal INTEGER NOT NULL,
    field TEXT NOT NULL CHECK (field IN ('reading','category','description','fact')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (kind, term_ordinal, field, ordinal),
    FOREIGN KEY (kind, term_ordinal) REFERENCES terms(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
PRAGMA user_version=2;
