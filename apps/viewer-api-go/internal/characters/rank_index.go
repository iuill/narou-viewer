package characters

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

// The payload follows character ordinal order. Each character has a length-
// prefixed list of (episode key, count) mentions and (episode key, text key)
// summaries. Text keys preserve exact deduplication without copying summaries.
type rankingIndex struct {
	episodeIDs []string
	payload    []byte
}

func writeRankingIndex(tx *sql.Tx, profiles []characterProfile) error {
	episodeKeys := map[string]uint64{}
	textKeys := map[string]uint64{}
	episodeIDs := make([]string, 0)
	payload := make([]byte, 0)
	episodeKey := func(id string) uint64 {
		key, ok := episodeKeys[id]
		if !ok {
			key = uint64(len(episodeIDs))
			episodeKeys[id] = key
			episodeIDs = append(episodeIDs, id)
		}
		return key
	}
	for _, profile := range profiles {
		var mentions []episodeMentionDoc
		if profile.ImportanceMetrics != nil {
			mentions = profile.ImportanceMetrics.EpisodeMentions
		}
		payload = binary.AppendUvarint(payload, uint64(len(mentions)))
		for _, mention := range mentions {
			payload = binary.AppendUvarint(payload, episodeKey(mention.EpisodeIndex))
			payload = binary.AppendVarint(payload, int64(mention.Count))
		}
		payload = binary.AppendUvarint(payload, uint64(len(profile.SummaryHistory)))
		for _, summary := range profile.SummaryHistory {
			text := strings.TrimSpace(summary.Text)
			key := textKeys[text]
			if key == 0 && text != "" {
				key = uint64(len(textKeys)) + 1
				textKeys[text] = key
			}
			payload = binary.AppendUvarint(payload, episodeKey(summary.EpisodeIndex))
			payload = binary.AppendUvarint(payload, key)
		}
	}
	ids, err := json.Marshal(episodeIDs)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO character_rank_index VALUES(?,?,?)", extractiondb.Profiles, string(ids), payload)
	return err
}

func readRankingIndex(tx *sql.Tx) (*rankingIndex, error) {
	var ids string
	var index rankingIndex
	err := tx.QueryRow("SELECT episode_ids,payload FROM character_rank_index WHERE kind=?", extractiondb.Profiles).Scan(&ids, &index.payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(ids), &index.episodeIDs); err != nil || index.episodeIDs == nil {
		return nil, errRankingIndex
	}
	return &index, nil
}

type indexedRankOwner struct {
	root    int
	name    int
	first   int
	merge   bool
	visible bool
}

func rankIndexedProfiles(tx *sql.Tx, index *rankingIndex, boundary string, order episodeorder.Order) (rankedProfiles, error) {
	rows, err := readRankingProfiles(tx, "")
	if err != nil {
		return rankedProfiles{}, err
	}
	events, err := readMerges(tx, extractiondb.Profiles)
	if err != nil {
		return rankedProfiles{}, err
	}
	targets := identityMergeTargets(events, boundary, order)
	active := map[string]bool{}
	for _, event := range events {
		if order.Within(event.EffectiveEpisodeIndex, boundary) {
			active[event.SourceCharacterID] = true
			active[event.TargetCharacterID] = true
		}
	}
	roots, ok := rankingMergeRoots(targets)
	if !ok {
		// Do not use an indexed ranking if a changed TOC produces a cyclic graph.
		return rankProfileRows(tx, boundary, order)
	}

	ordinals := make(map[string]int, len(rows))
	for _, row := range rows {
		ordinals[row.record.CharacterID] = row.ordinal
	}
	owners := make([]indexedRankOwner, len(rows))
	names := map[string]int{}
	result := rankedProfiles{
		ordinals:     make(map[string]int, len(rows)),
		mergedOwners: make(map[string][]int),
		mergeEvents:  events,
	}
	var affected []characterProfile
	for i, row := range rows {
		if row.ordinal != i {
			return rankedProfiles{}, errRankingIndex
		}
		profile := row.profile()
		id := profile.CharacterID
		if !active[id] {
			if order.Within(profile.FirstAppearanceEpisodeIndex, boundary) {
				owners[i] = indexedRankOwner{root: i, visible: true}
				result.ordinals[id] = i
				result.profiles = append(result.profiles, profile)
			}
			continue
		}
		root := id
		if target := roots[id]; target != "" {
			if _, exists := ordinals[target]; exists {
				root = target
			}
		}
		name := strings.TrimSpace(profile.CanonicalName.Text)
		if name != "" && names[name] == 0 {
			names[name] = len(names) + 1
		}
		owners[i] = indexedRankOwner{
			root: ordinals[root], name: names[name], first: order[profile.FirstAppearanceEpisodeIndex],
			merge: true, visible: true,
		}
		result.mergedOwners[root] = append(result.mergedOwners[root], i)
		affected = append(affected, profile)
	}
	// Project only names and first appearances here. Full histories are read
	// after category filtering and pagination.
	for _, profile := range projectMergedProfiles(affected, events, boundary, order) {
		if order.Within(profile.FirstAppearanceEpisodeIndex, boundary) {
			result.profiles = append(result.profiles, profile)
		}
	}

	totals, summaries, err := index.totals(owners, order, order[boundary])
	if err != nil {
		return rankedProfiles{}, err
	}
	snapshots := make([]importanceSnapshot, 0, len(result.profiles))
	for _, profile := range result.profiles {
		ordinal := ordinals[profile.CharacterID]
		t := totals[ordinal]
		if t.count == 0 {
			t.count, t.mentions = 1, 1
		}
		first := order[profile.FirstAppearanceEpisodeIndex]
		snapshots = append(snapshots, scoreImportance(profile, order[boundary], first, t.count, t.mentions, max(first, t.last), summaries[ordinal]))
	}
	result.importance = classifyImportance(snapshots)
	return result, nil
}

// Resolve chains to their final target once, without expanding histories.
func rankingMergeRoots(targets map[string]string) (map[string]string, bool) {
	roots := make(map[string]string, len(targets))
	visiting := make(map[string]bool, len(targets))
	var resolve func(string) (string, bool)
	resolve = func(id string) (string, bool) {
		if target, ok := roots[id]; ok {
			return target, true
		}
		if visiting[id] {
			return "", false
		}
		next := targets[id]
		if next == "" {
			return id, true
		}
		visiting[id] = true
		root, ok := resolve(next)
		delete(visiting, id)
		if ok {
			roots[id] = root
		}
		return root, ok
	}
	for id := range targets {
		if _, ok := resolve(id); !ok {
			return nil, false
		}
	}
	return roots, true
}

var errRankingIndex = errors.New("invalid extraction character ranking index")

type rankingMetricKey struct {
	owner, episode int
	value          uint64
}

type rankingDecoder []byte

func (d *rankingDecoder) uint() (uint64, bool) {
	value, n := binary.Uvarint(*d)
	if n <= 0 {
		return 0, false
	}
	*d = (*d)[n:]
	return value, true
}

func (d *rankingDecoder) count() (int, bool) {
	value, n := binary.Varint(*d)
	if n <= 0 {
		return 0, false
	}
	*d = (*d)[n:]
	return int(value), true
}

func (index *rankingIndex) totals(owners []indexedRankOwner, order episodeorder.Order, boundary int) ([]mentionTotals, []int, error) {
	positions := make([]int, len(index.episodeIDs))
	for key, id := range index.episodeIDs {
		positions[key] = order[id]
	}
	totals := make([]mentionTotals, len(owners))
	summaries := make([]int, len(owners))
	seenMentions := map[rankingMetricKey]bool{}
	seenSummaries := map[rankingMetricKey]bool{}
	d := rankingDecoder(index.payload)
	for _, owner := range owners {
		n, ok := d.uint()
		if !ok {
			return nil, nil, errRankingIndex
		}
		for range n {
			key, keyOK := d.uint()
			count, countOK := d.count()
			if !keyOK || !countOK || key >= uint64(len(positions)) {
				return nil, nil, errRankingIndex
			}
			pos := positions[key]
			if !owner.visible || pos == 0 || pos > boundary {
				continue
			}
			addIndexedMention(&totals[owner.root], seenMentions, owner, pos, count)
		}
		// The row-based merge path gives each character without any stored
		// mentions one mention at their first appearance, before merging.
		if n == 0 && owner.merge && owner.first > 0 && owner.first <= boundary {
			addIndexedMention(&totals[owner.root], seenMentions, owner, owner.first, 1)
		}
		n, ok = d.uint()
		if !ok {
			return nil, nil, errRankingIndex
		}
		for range n {
			key, keyOK := d.uint()
			text, textOK := d.uint()
			if !keyOK || !textOK || key >= uint64(len(positions)) {
				return nil, nil, errRankingIndex
			}
			pos := positions[key]
			if !owner.visible || pos == 0 || pos > boundary {
				continue
			}
			if owner.merge {
				k := rankingMetricKey{owner.root, pos, text}
				if text == 0 || seenSummaries[k] {
					continue
				}
				seenSummaries[k] = true
			}
			summaries[owner.root]++
		}
	}
	if len(d) != 0 {
		return nil, nil, errRankingIndex
	}
	return totals, summaries, nil
}

func addIndexedMention(total *mentionTotals, seen map[rankingMetricKey]bool, owner indexedRankOwner, position, count int) {
	if owner.merge {
		if owner.name == 0 {
			return
		}
		key := rankingMetricKey{owner.root, position, uint64(owner.name)}
		if !seen[key] {
			seen[key] = true
			total.count++
		}
		count = max(1, count)
	} else {
		total.count++
	}
	total.mentions += count
	total.last = max(total.last, position)
}
