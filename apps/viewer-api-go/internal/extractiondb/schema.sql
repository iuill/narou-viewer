CREATE TABLE result_sets (
    kind TEXT PRIMARY KEY,
    frontier TEXT
) STRICT;
CREATE TABLE character_allocator (
    kind TEXT PRIMARY KEY CHECK (kind = 'character_events') REFERENCES result_sets(kind) ON DELETE CASCADE,
    next_ordinal INTEGER NOT NULL
) STRICT;
CREATE TABLE character_records (
    kind TEXT NOT NULL REFERENCES result_sets(kind) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    character_id TEXT NOT NULL,
    first_episode_id TEXT NOT NULL,
    PRIMARY KEY (kind, ordinal)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX character_records_by_id ON character_records(kind, character_id);
CREATE TABLE character_names (
    kind TEXT NOT NULL,
    character_ordinal INTEGER NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('canonical','preferred','full','full_history','alias')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    lookup_name TEXT NOT NULL,
    PRIMARY KEY (kind, character_ordinal, role, ordinal),
    FOREIGN KEY (kind, character_ordinal) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX character_names_lookup ON character_names(kind, lookup_name, character_ordinal, episode_id);
CREATE TABLE character_versions (
    kind TEXT NOT NULL,
    character_ordinal INTEGER NOT NULL,
    field TEXT NOT NULL CHECK (field IN ('appearance','personality','summary','gender','gender_history')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (kind, character_ordinal, ordinal),
    FOREIGN KEY (kind, character_ordinal) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX character_summary_by_episode ON character_versions(kind, episode_id, character_ordinal) WHERE field = 'summary';
CREATE TABLE character_mentions (
    kind TEXT NOT NULL,
    character_ordinal INTEGER NOT NULL,
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    count INTEGER NOT NULL,
    PRIMARY KEY (kind, character_ordinal, ordinal),
    FOREIGN KEY (kind, character_ordinal) REFERENCES character_records(kind, ordinal) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX character_mentions_by_episode ON character_mentions(kind, episode_id, character_ordinal, count);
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
    ordinal INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    lookup_name TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX terms_lookup ON terms(lookup_name, ordinal, name);
CREATE TABLE term_versions (
    term_ordinal INTEGER NOT NULL REFERENCES terms(ordinal) ON DELETE CASCADE,
    field TEXT NOT NULL CHECK (field IN ('reading','category','description','fact')),
    ordinal INTEGER NOT NULL,
    episode_id TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (term_ordinal, field, ordinal)
) STRICT, WITHOUT ROWID;
-- Derived ranking data is published and discarded with the character profiles.
CREATE TABLE character_rank_index (
    kind TEXT PRIMARY KEY CHECK (kind = 'character_profiles') REFERENCES result_sets(kind) ON DELETE CASCADE,
    episode_ids TEXT NOT NULL,
    payload BLOB NOT NULL
) STRICT;
PRAGMA user_version=3;
