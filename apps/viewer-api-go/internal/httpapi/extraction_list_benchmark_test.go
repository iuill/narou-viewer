package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

// BenchmarkExtractionListRead invokes both real list handlers against synthetic
// state. Run each mode as a separate test process to measure peak RSS. The
// optional JSON directory saves responses for browser rendering measurements.
func BenchmarkExtractionListRead(b *testing.B) {
	for _, size := range []int{2000, 5000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			dataDir := b.TempDir()
			f := extractionListFixture(b, dataDir, size)
			server := &Server{dataDir: dataDir, library: library.NewServiceWithFetcher(dataDir, f)}
			for _, mode := range []string{"characters", "terms", "both"} {
				b.Run(mode, func(b *testing.B) {
					read := func(kind string) *httptest.ResponseRecorder {
						req := httptest.NewRequest(http.MethodGet, "/"+kind+"?upToEpisodeIndex="+strconv.Itoa(size), nil)
						res := httptest.NewRecorder()
						if kind == "characters" {
							server.handleCharacters(res, req, extractionListNovelID)
						} else {
							server.handleTerms(res, req, extractionListNovelID)
						}
						return res
					}
					var response *httptest.ResponseRecorder
					b.ReportAllocs()
					for b.Loop() {
						if mode == "both" {
							var wg sync.WaitGroup
							wg.Go(func() { response = read("characters") })
							terms := read("terms")
							wg.Wait()
							if terms.Code != http.StatusOK || !bytes.Contains(terms.Body.Bytes(), []byte(`"status":"ready"`)) {
								b.Fatal(terms.Body.String())
							}
						} else {
							response = read(mode)
						}
						if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"status":"ready"`)) {
							b.Fatal(response.Body.String())
						}
					}
					if dir := os.Getenv("EXTRACTION_LIST_BENCH_JSON_DIR"); dir != "" && mode != "both" {
						path := filepath.Join(dir, fmt.Sprintf("%d-%s.json", size, mode))
						if err := os.WriteFile(path, response.Body.Bytes(), 0o600); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}

var extractionListNovelID = library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})

type extractionListFetcher struct {
	work     fetcher.LibraryWork
	episodes []fetcher.LibraryEpisode
}

func (f extractionListFetcher) ListLibraryWorks(context.Context) ([]fetcher.LibraryWork, error) {
	return []fetcher.LibraryWork{f.work}, nil
}

func (f extractionListFetcher) GetLibraryToc(context.Context, int) (fetcher.LibraryWork, []fetcher.LibraryEpisode, error) {
	return f.work, f.episodes, nil
}

func (f extractionListFetcher) GetLibraryEpisode(context.Context, int, string) (fetcher.LibraryEpisodeResponse, error) {
	return fetcher.LibraryEpisodeResponse{}, fmt.Errorf("list should not load episode bodies")
}

func extractionListFixture(b *testing.B, dataDir string, size int) extractionListFetcher {
	b.Helper()
	f := extractionListFetcher{
		work:     fetcher.LibraryWork{ID: 1, Site: "syosetu", SiteWorkID: "n1234", Title: "合成の長編", EpisodeLen: size},
		episodes: make([]fetcher.LibraryEpisode, size),
	}
	ids := make([]string, size)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
		f.episodes[i] = fetcher.LibraryEpisode{EpisodeID: ids[i], SiteEpisodeID: ids[i], SortOrder: i, DisplayIndex: ids[i], BodyStatus: "complete"}
	}
	err := extractiondb.Update(filepath.Join(dataDir, "state"), extractionListNovelID, func(tx *sql.Tx) error {
		publish := func(kind string, header any, total int, generate func(int) any) error {
			if err := extractiondb.Replace(tx, kind, header, []any{}); err != nil {
				return err
			}
			stmt, err := tx.Prepare("INSERT INTO records VALUES (?,?,?)")
			if err != nil {
				return err
			}
			defer stmt.Close()
			for i := range total {
				raw, err := json.Marshal(generate(i))
				if err != nil {
					return err
				}
				if _, err := stmt.Exec(kind, i, raw); err != nil {
					return err
				}
			}
			return nil
		}
		header := map[string]any{"NovelID": extractionListNovelID, "ProcessedUpToEpisodeIndex": strconv.Itoa(size), "SchemaVersion": 1}
		for _, kind := range []string{extractiondb.Profiles, extractiondb.Events} {
			meta := map[string]any{}
			for k, v := range header {
				meta[k] = v
			}
			if kind == extractiondb.Events {
				digests := make([]map[string]string, 0, size)
				for _, id := range ids {
					digests = append(digests, map[string]string{"EpisodeIndex": id, "ContentEtag": "synthetic"})
				}
				meta["EpisodeEtags"] = digests
			}
			if err := publish(kind, meta, size*2710/2000, func(i int) any {
				start := i % (size - 119)
				name := fmt.Sprintf("合成人物%05d", i)
				row := map[string]any{"CharacterID": fmt.Sprintf("char-%05d", i), "CanonicalName": map[string]string{"Text": name, "EpisodeIndex": ids[start]}, "FirstAppearanceEpisodeIndex": ids[start]}
				history := make([]map[string]any, 0, 120)
				for j := range 120 {
					value := map[string]any{"EpisodeIndex": ids[start+j], "Count": 2}
					if kind == extractiondb.Events {
						value["Text"] = name
					}
					history = append(history, value)
				}
				if kind == extractiondb.Events {
					row["Mentions"] = history
				} else {
					row["ImportanceMetrics"] = map[string]any{"EpisodeMentions": history}
				}
				return row
			}); err != nil {
				return err
			}
		}
		return publish(extractiondb.Terms, header, size*665/2000, func(i int) any {
			start := i % (size - 23)
			facts := make([]map[string]string, 0, 24)
			for j := range 24 {
				facts = append(facts, map[string]string{"episodeIndex": ids[start+j], "text": fmt.Sprintf("用語の合成事実%d。", j+1)})
			}
			return map[string]any{"term": fmt.Sprintf("合成用語%05d", i), "categoryHistory": []map[string]string{{"episodeIndex": ids[start], "category": "place"}}, "descriptionFacts": facts}
		})
	})
	if err != nil {
		b.Fatal(err)
	}

	return f
}
