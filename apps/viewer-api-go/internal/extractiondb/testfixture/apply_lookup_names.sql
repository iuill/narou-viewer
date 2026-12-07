UPDATE character_names
SET lookup_name = fixture_lookup_names.normalized
FROM fixture_lookup_names
WHERE character_names.kind = (SELECT kind FROM fixture_input)
  AND character_names.value = fixture_lookup_names.name;
UPDATE terms
SET lookup_name = fixture_lookup_names.normalized
FROM fixture_lookup_names
WHERE (SELECT kind FROM fixture_input)='term_profiles'
  AND terms.name = fixture_lookup_names.name;
DROP TABLE fixture_lookup_names;
DROP TABLE fixture_input;
