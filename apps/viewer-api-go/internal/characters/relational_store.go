package characters

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

type storedCharacter struct {
	ordinal int
	record  characterEventRecord
}

func storeCharacterRows(w *extractiondb.Writer, kind string, ordinal int, value storedCharacter) error {
	r := value.record
	if err := w.Exec("INSERT INTO character_records VALUES(?,?,?,?)", kind, ordinal, r.CharacterID, r.FirstAppearanceEpisodeIndex); err != nil {
		return err
	}
	names := []struct {
		role   string
		values []textVersion
	}{
		{"canonical", []textVersion{r.CanonicalName}}, {"preferred", r.PreferredNames}, {"full", derefTextVersion(r.FullName)}, {"full_history", r.FullNameHistory}, {"alias", r.Aliases},
	}
	for _, group := range names {
		for i, v := range group.values {
			if err := w.Exec("INSERT INTO character_names VALUES(?,?,?,?,?,?,?)", kind, ordinal, group.role, i, v.EpisodeIndex, v.Text, extractiondb.LookupName(v.Text)); err != nil {
				return err
			}
		}
	}
	for i, v := range r.Facts {
		if err := w.Exec("INSERT INTO character_versions VALUES(?,?,?,?,?,?)", kind, ordinal, v.Kind, i, v.EpisodeIndex, v.Text); err != nil {
			return err
		}
	}
	nextVersion := len(r.Facts)
	for _, group := range []struct {
		field  string
		values []textVersion
	}{
		{"gender", derefTextVersion(r.Gender)}, {"gender_history", r.GenderHistory},
	} {
		for _, v := range group.values {
			if err := w.Exec("INSERT INTO character_versions VALUES(?,?,?,?,?,?)", kind, ordinal, group.field, nextVersion, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
			nextVersion++
		}
	}

	for i, v := range r.Mentions {
		if err := w.Exec("INSERT INTO character_mentions VALUES(?,?,?,?,?,?)", kind, ordinal, i, v.EpisodeIndex, v.Text, v.Count); err != nil {
			return err
		}
	}
	return nil
}

// A lookup passes only the ordinals of candidates and their visible merge
// relatives. Each detail query uses the same owner filter.
func readCharacterRows(tx *sql.Tx, kind string, owners []int, keepMentions bool) ([]storedCharacter, error) {
	var ownerSet []byte
	if owners != nil {
		var err error
		ownerSet, err = json.Marshal(owners)
		if err != nil {
			return nil, err
		}
	}
	var result []storedCharacter
	scan := func(selectFrom, ownerColumn, order string, fn func(*sql.Rows) error) error {
		where := " WHERE kind=?"
		args := []any{kind}
		if owners != nil {
			where += " AND " + ownerColumn + " IN (SELECT value FROM json_each(?))"
			args = append(args, string(ownerSet))
		}
		return extractiondb.Rows(tx, selectFrom+where+" ORDER BY "+order, fn, args...)
	}
	positions := map[int]int{}
	err := scan("SELECT ordinal,character_id,first_episode_id FROM character_records", "ordinal", "ordinal", func(rows *sql.Rows) error {
		var owner int
		var v storedCharacter
		if err := rows.Scan(&owner, &v.record.CharacterID, &v.record.FirstAppearanceEpisodeIndex); err != nil {
			return err
		}
		positions[owner] = len(result)
		v.ordinal = owner
		result = append(result, v)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = scan("SELECT character_ordinal,role,episode_id,value FROM character_names", "character_ordinal", "character_ordinal,role,ordinal", func(rows *sql.Rows) error {
		var owner int
		var role string
		var v textVersion
		if err := rows.Scan(&owner, &role, &v.EpisodeIndex, &v.Text); err != nil {
			return err
		}
		r := &result[positions[owner]].record
		switch role {
		case "canonical":
			r.CanonicalName = v
		case "preferred":
			r.PreferredNames = append(r.PreferredNames, v)
		case "full":
			r.FullName = &v
		case "full_history":
			r.FullNameHistory = append(r.FullNameHistory, v)
		case "alias":
			r.Aliases = append(r.Aliases, v)
		default:
			return fmt.Errorf("unknown character name role %q", role)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = scan("SELECT character_ordinal,field,episode_id,value FROM character_versions", "character_ordinal", "character_ordinal,ordinal", func(rows *sql.Rows) error {
		var owner int
		var field string
		var v characterFact
		if err := rows.Scan(&owner, &field, &v.EpisodeIndex, &v.Text); err != nil {
			return err
		}
		r := &result[positions[owner]].record
		switch field {
		case "gender":
			r.Gender = &textVersion{EpisodeIndex: v.EpisodeIndex, Text: v.Text}
		case "gender_history":
			r.GenderHistory = append(r.GenderHistory, textVersion{EpisodeIndex: v.EpisodeIndex, Text: v.Text})
		case string(appearanceFact), string(personalityFact), string(summaryFact):
			v.Kind = characterFactKind(field)
			r.Facts = append(r.Facts, v)
		default:
			return fmt.Errorf("unknown character version field %q", field)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !keepMentions {
		return result, nil
	}
	err = scan("SELECT character_ordinal,episode_id,value,count FROM character_mentions", "character_ordinal", "character_ordinal,ordinal", func(rows *sql.Rows) error {
		var owner int
		var v characterMention
		if err := rows.Scan(&owner, &v.EpisodeIndex, &v.Text, &v.Count); err != nil {
			return err
		}
		r := &result[positions[owner]].record
		r.Mentions = append(r.Mentions, v)
		return nil
	})
	return result, err
}

// readRankingProfiles leaves future profiles and detail-only names in SQLite.
// Keep the canonical spelling for the existing ranking tie-breaker.
func readRankingProfiles(tx *sql.Tx, scope string) ([]storedCharacter, error) {
	var result []storedCharacter
	query := `SELECT r.ordinal,r.character_id,r.first_episode_id,n.role,n.episode_id,n.value
 FROM character_records r
 LEFT JOIN character_names n ON n.kind=r.kind AND n.character_ordinal=r.ordinal AND n.role IN ('canonical','preferred','alias')
 WHERE r.kind=?`
	args := []any{extractiondb.Profiles}
	if scope != "" {
		query += " AND r.first_episode_id IN (SELECT value FROM json_each(?))"
		args = append(args, scope)
	}
	query += " ORDER BY r.ordinal,n.role,n.ordinal"
	err := extractiondb.Rows(tx, query, func(rows *sql.Rows) error {
		var ordinal int
		var id, first string
		var role, episode, name sql.NullString
		if err := rows.Scan(&ordinal, &id, &first, &role, &episode, &name); err != nil {
			return err
		}
		if len(result) == 0 || result[len(result)-1].ordinal != ordinal {
			result = append(result, storedCharacter{ordinal: ordinal, record: characterEventRecord{CharacterID: id, FirstAppearanceEpisodeIndex: first}})
		}
		profile := &result[len(result)-1].record
		value := textVersion{Text: name.String, EpisodeIndex: episode.String}
		switch role.String {
		case "canonical":
			profile.CanonicalName = value
		case "preferred":
			profile.PreferredNames = append(profile.PreferredNames, value)
		case "alias":
			profile.Aliases = append(profile.Aliases, value)
		}
		return nil
	}, args...)
	return result, err
}

func readProfileOrdinals(tx *sql.Tx, ids []string) ([]int, error) {
	filter, err := json.Marshal(ids)
	owners := []int{}
	if err != nil {
		return owners, err
	}
	err = extractiondb.Rows(tx, `SELECT ordinal FROM character_records
 WHERE kind=? AND character_id IN (SELECT value FROM json_each(?)) ORDER BY ordinal`, func(rows *sql.Rows) error {
		var ordinal int
		if err := rows.Scan(&ordinal); err != nil {
			return err
		}
		owners = append(owners, ordinal)
		return nil
	}, extractiondb.Profiles, string(filter))
	return owners, err
}

func profileRow(p characterProfile) storedCharacter {
	r := characterEventRecord{CharacterID: p.CharacterID, FirstAppearanceEpisodeIndex: p.FirstAppearanceEpisodeIndex, CanonicalName: p.CanonicalName,
		PreferredNames: p.PreferredNames, FullName: p.FullName, FullNameHistory: p.FullNameHistory, Gender: p.Gender, GenderHistory: p.GenderHistory, Aliases: p.Aliases}
	for _, group := range []struct {
		kind     characterFactKind
		versions []historyVersion
	}{{appearanceFact, p.AppearanceHistory}, {personalityFact, p.PersonalityHistory}, {summaryFact, p.SummaryHistory}} {
		for _, v := range group.versions {
			r.Facts = append(r.Facts, characterFact{Kind: group.kind, Text: v.Text, EpisodeIndex: v.EpisodeIndex})
		}
	}
	if p.ImportanceMetrics != nil {
		for _, v := range p.ImportanceMetrics.EpisodeMentions {
			r.Mentions = append(r.Mentions, characterMention{EpisodeIndex: v.EpisodeIndex, Count: v.Count})
		}
	}
	return storedCharacter{record: r}
}

func (v storedCharacter) profile() characterProfile {
	r := v.record
	p := characterProfile{CharacterID: r.CharacterID, FirstAppearanceEpisodeIndex: r.FirstAppearanceEpisodeIndex, CanonicalName: r.CanonicalName,
		PreferredNames: r.PreferredNames, FullName: r.FullName, FullNameHistory: r.FullNameHistory, Gender: r.Gender, GenderHistory: r.GenderHistory, Aliases: r.Aliases}
	for _, f := range r.Facts {
		value := historyVersion{Text: f.Text, EpisodeIndex: f.EpisodeIndex}
		switch f.Kind {
		case appearanceFact:
			p.AppearanceHistory = append(p.AppearanceHistory, value)
		case personalityFact:
			p.PersonalityHistory = append(p.PersonalityHistory, value)
		case summaryFact:
			p.SummaryHistory = append(p.SummaryHistory, value)
		}
	}
	if len(r.Mentions) > 0 {
		p.ImportanceMetrics = &importanceMetricsDoc{}
		for _, m := range r.Mentions {
			p.ImportanceMetrics.EpisodeMentions = append(p.ImportanceMetrics.EpisodeMentions, episodeMentionDoc{EpisodeIndex: m.EpisodeIndex, Count: m.Count})
		}
	}
	return p
}

func readMerges(tx *sql.Tx, kind string) (result []identityMergeEvent, err error) {
	err = extractiondb.Rows(tx, "SELECT source_id,target_id,episode_id FROM character_merges WHERE kind=? ORDER BY ordinal", func(rows *sql.Rows) error {
		var v identityMergeEvent
		if err := rows.Scan(&v.SourceCharacterID, &v.TargetCharacterID, &v.EffectiveEpisodeIndex); err != nil {
			return err
		}
		result = append(result, v)
		return nil
	}, kind)
	return
}

func writeMerges(w *extractiondb.Writer, kind string, values []identityMergeEvent) error {
	for i, v := range values {
		if err := w.Exec("INSERT INTO character_merges VALUES(?,?,?,?,?)", kind, i, v.SourceCharacterID, v.TargetCharacterID, v.EffectiveEpisodeIndex); err != nil {
			return err
		}
	}
	return nil
}

func replaceProfiles(tx *sql.Tx, h profilesHeader, profiles []characterProfile) error {
	kind := extractiondb.Profiles
	if err := extractiondb.ReplaceFrontier(tx, kind, h.ProcessedUpToEpisodeIndex); err != nil {
		return err
	}
	w := extractiondb.Writer{Tx: tx}
	defer w.Close()
	if err := writeMerges(&w, kind, h.IdentityMergeEvents); err != nil {
		return err
	}
	for i, v := range profiles {
		if err := storeCharacterRows(&w, kind, i, profileRow(v)); err != nil {
			return err
		}
	}
	return writeRankingIndex(tx, profiles)
}

func readProfiles(tx *sql.Tx) (profilesDocument, bool, error) {
	kind := extractiondb.Profiles
	frontier, ok, err := extractiondb.ReadFrontier(tx, kind)
	if err != nil || !ok {
		return profilesDocument{}, ok, err
	}
	merges, err := readMerges(tx, kind)
	if err != nil {
		return profilesDocument{}, false, err
	}
	profiles, err := readProfileDetails(tx, nil)
	return profilesDocument{profilesHeader: profilesHeader{ProcessedUpToEpisodeIndex: frontier, IdentityMergeEvents: merges}, Characters: profiles}, err == nil, err
}

func readProfileDetails(tx *sql.Tx, owners []int) ([]characterProfile, error) {
	values, err := readCharacterRows(tx, extractiondb.Profiles, owners, true)
	if err != nil {
		return nil, err
	}
	profiles := make([]characterProfile, 0, len(values))
	for _, v := range values {
		profiles = append(profiles, v.profile())
	}
	return profiles, nil
}

func readDigests(tx *sql.Tx) (result []episodeEtag, err error) {
	err = extractiondb.Rows(tx, "SELECT episode_id,content_etag FROM extracted_episodes WHERE kind=? ORDER BY ordinal", func(rows *sql.Rows) error {
		var v episodeEtag
		if err := rows.Scan(&v.EpisodeIndex, &v.ContentEtag); err != nil {
			return err
		}
		result = append(result, v)
		return nil
	}, extractiondb.Events)
	return
}

func readEventDocument(tx *sql.Tx, keep bool) (doc characterEventsDocument, ok bool, err error) {
	kind := extractiondb.Events
	frontier, ok, err := extractiondb.ReadFrontier(tx, kind)
	if err != nil || !ok {
		return doc, ok, err
	}
	doc.ProcessedUpToEpisodeIndex = frontier
	err = tx.QueryRow("SELECT next_ordinal FROM character_allocator WHERE kind=?", kind).Scan(&doc.NextCharacterOrdinal)
	if err != nil && err != sql.ErrNoRows {
		return doc, false, err
	}
	if doc.EpisodeEtags, err = readDigests(tx); err != nil {
		return doc, false, err
	}
	if doc.IdentityMergeEvents, err = readMerges(tx, kind); err != nil {
		return doc, false, err
	}
	err = extractiondb.Rows(tx, "SELECT character_id,merged_into FROM retired_characters WHERE kind=? ORDER BY ordinal", func(rows *sql.Rows) error {
		var v retiredCharacterID
		if err := rows.Scan(&v.CharacterID, &v.MergedInto); err != nil {
			return err
		}
		doc.RetiredCharacterIDs = append(doc.RetiredCharacterIDs, v)
		return nil
	}, kind)
	if err != nil {
		return doc, false, err
	}
	unresolved := map[int]int{}
	err = extractiondb.Rows(tx, "SELECT ordinal,mention,episode_id,reason FROM unresolved_mentions WHERE kind=? ORDER BY ordinal", func(rows *sql.Rows) error {
		var i int
		var v unresolvedMention
		if err := rows.Scan(&i, &v.Mention, &v.EpisodeIndex, &v.Reason); err != nil {
			return err
		}
		unresolved[i] = len(doc.UnresolvedMentions)
		doc.UnresolvedMentions = append(doc.UnresolvedMentions, v)
		return nil
	}, kind)
	if err != nil {
		return doc, false, err
	}
	err = extractiondb.Rows(tx, "SELECT owner,character_id FROM unresolved_candidates WHERE kind=? ORDER BY owner,ordinal", func(rows *sql.Rows) error {
		var i int
		var id string
		if err := rows.Scan(&i, &id); err != nil {
			return err
		}
		v := &doc.UnresolvedMentions[unresolved[i]]
		v.CandidateIDs = append(v.CandidateIDs, id)
		return nil
	}, kind)
	if err != nil || !keep {
		return doc, err == nil, err
	}
	rows, err := readCharacterRows(tx, kind, nil, true)
	if err != nil {
		return doc, false, err
	}
	for _, v := range rows {
		doc.Characters = append(doc.Characters, v.record)
	}
	return doc, true, nil
}

func replaceEvents(tx *sql.Tx, doc characterEventsDocument) error {
	kind := extractiondb.Events
	if err := extractiondb.ReplaceFrontier(tx, kind, doc.ProcessedUpToEpisodeIndex); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO character_allocator VALUES(?,?)", kind, doc.NextCharacterOrdinal); err != nil {
		return err
	}
	w := extractiondb.Writer{Tx: tx}
	defer w.Close()
	if err := writeMerges(&w, kind, doc.IdentityMergeEvents); err != nil {
		return err
	}
	for i, r := range doc.Characters {
		if err := storeCharacterRows(&w, kind, i, storedCharacter{record: r}); err != nil {
			return err
		}
	}
	for i, v := range doc.EpisodeEtags {
		if err := w.Exec("INSERT INTO extracted_episodes VALUES(?,?,?,?)", kind, i, v.EpisodeIndex, v.ContentEtag); err != nil {
			return err
		}
	}
	for i, v := range doc.RetiredCharacterIDs {
		if err := w.Exec("INSERT INTO retired_characters VALUES(?,?,?,?)", kind, i, v.CharacterID, v.MergedInto); err != nil {
			return err
		}
	}
	for i, v := range doc.UnresolvedMentions {
		if err := w.Exec("INSERT INTO unresolved_mentions VALUES(?,?,?,?,?)", kind, i, v.Mention, v.EpisodeIndex, v.Reason); err != nil {
			return err
		}
		for j, id := range v.CandidateIDs {
			if err := w.Exec("INSERT INTO unresolved_candidates VALUES(?,?,?,?)", kind, i, j, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Avoid fetching unresolved mentions, name data, or other worker-only state
// when a reader needs just the verified extraction prefix.
func readEventFrontier(tx *sql.Tx) (characterEventsHeader, error) {
	frontier, ok, err := extractiondb.ReadFrontier(tx, extractiondb.Events)
	if err != nil || !ok {
		return characterEventsHeader{}, err
	}
	digests, err := readDigests(tx)
	return characterEventsHeader{ProcessedUpToEpisodeIndex: frontier, EpisodeEtags: digests}, err
}
