-- Synthetic fixture adapter only. Runtime storage never serializes these rows.
DELETE FROM result_sets WHERE kind IN (SELECT kind FROM fixture_input);
INSERT INTO result_sets
SELECT kind, COALESCE(header->>'novel_id',''), COALESCE(header->>'schema_version',0),
       header->>'processed_up_to_episode_index', COALESCE(header->>'next_character_ordinal',0)
FROM fixture_input;

INSERT INTO character_records
SELECT kind, r.key, COALESCE(r.value->>'character_id',''), COALESCE(r.value->>'first_appearance_episode_index',''),
       COALESCE(json_type(r.value,'$.importance_metrics')='object',0)
FROM fixture_input, json_each(records) r WHERE kind <> 'term_profiles';

INSERT INTO character_names
WITH fields(role,path,single) AS (VALUES
 ('canonical','$.canonical_name',1), ('preferred','$.preferred_names',0),
 ('full','$.full_name',1), ('full_history','$.full_name_history',0),
 ('gender','$.gender',1), ('gender_history','$.gender_history',0), ('alias','$.aliases',0))
SELECT kind,r.key,role,n.key,COALESCE(n.value->>'episode_index',''),COALESCE(n.value->>'text',''),
       lower(trim(COALESCE(n.value->>'text','')))
FROM fixture_input,json_each(records) r,fields,
 json_each(CASE WHEN single THEN json_array(json_extract(r.value,fields.path))
                ELSE json_extract(r.value,fields.path) END) n
WHERE kind <> 'term_profiles' AND n.type='object';

INSERT INTO character_versions
WITH fields(field,path) AS (VALUES ('appearance','$.appearance_history'),
 ('personality','$.personality_history'),('summary','$.summary_history'),('','$.facts'))
SELECT kind,r.key,COALESCE(NULLIF(field,''),h.value->>'kind','summary'),h.key,
       COALESCE(h.value->>'episode_index',''),COALESCE(h.value->>'text','')
FROM fixture_input,json_each(records) r,fields,json_each(r.value,fields.path) h
WHERE kind <> 'term_profiles';

INSERT INTO character_mentions
SELECT kind,r.key,m.key,COALESCE(m.value->>'episode_index',''),COALESCE(m.value->>'text',''),
       COALESCE(m.value->>'count',0)
FROM fixture_input,json_each(records) r,json_each(r.value,
 CASE WHEN kind='character_events' THEN '$.mentions' ELSE '$.importance_metrics.episode_mentions' END) m
WHERE kind <> 'term_profiles';

INSERT INTO character_merges
SELECT kind,m.key,m.value->>'source_character_id',m.value->>'target_character_id',m.value->>'effective_episode_index'
FROM fixture_input,json_each(header,'$.identity_merge_events') m;

INSERT INTO extracted_episodes
SELECT kind,e.key,e.value->>'episode_index',COALESCE(e.value->>'content_etag','')
FROM fixture_input,json_each(header,'$.episode_etags') e;

INSERT INTO terms
SELECT kind,r.key,r.value->>'term',lower(trim(r.value->>'term'))
FROM fixture_input,json_each(records) r WHERE kind='term_profiles';

INSERT INTO term_versions
WITH fields(field,path,key) AS (VALUES ('reading','$.reading_history','text'),('category','$.category_history','category'),
 ('description','$.description_history','text'),('fact','$.description_facts','text'))
SELECT kind,r.key,field,h.key,h.value->>'episode_index',h.value->>fields.key
FROM fixture_input,json_each(records) r,fields,json_each(r.value,fields.path) h WHERE kind='term_profiles';
