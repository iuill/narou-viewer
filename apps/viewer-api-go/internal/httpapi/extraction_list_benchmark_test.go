package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb/testfixture"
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
			for _, mode := range []string{"characters", "terms", "both", "lookup"} {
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
						} else if mode == "lookup" {
							request := httptest.NewRequest(http.MethodPost, "/selection-lookup", strings.NewReader(
								`{"text":"合成人物00000","upToEpisodeIndex":"`+strconv.Itoa(size)+`"}`))
							request.Header.Set("Content-Type", "application/json")
							response = httptest.NewRecorder()
							server.handleSelectionLookup(response, request, extractionListNovelID)
						} else {
							response = read(mode)
						}
						expected := `"status":"ready"`
						if mode == "lookup" {
							expected = `"characterId":"char-00000"`
						}
						if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(expected)) {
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
			rows := make([]any, 0, total)
			for i := range total {
				rows = append(rows, generate(i))
			}
			return testfixture.Insert(tx, kind, header, rows)
		}
		header := map[string]any{"novel_id": extractionListNovelID, "processed_up_to_episode_index": strconv.Itoa(size), "schema_version": 1}
		for _, kind := range []string{extractiondb.Profiles, extractiondb.Events} {
			meta := map[string]any{}
			for k, v := range header {
				meta[k] = v
			}
			if kind == extractiondb.Events {
				digests := make([]map[string]string, 0, size)
				for _, id := range ids {
					digests = append(digests, map[string]string{"episode_index": id, "content_etag": "synthetic"})
				}
				meta["episode_etags"] = digests
			}
			if err := publish(kind, meta, size*2710/2000, func(i int) any {
				start := i % (size - 119)
				name := fmt.Sprintf("合成人物%05d", i)
				row := map[string]any{"character_id": fmt.Sprintf("char-%05d", i), "canonical_name": map[string]string{"text": name, "episode_index": ids[start]}, "first_appearance_episode_index": ids[start]}
				history := make([]map[string]any, 0, 120)
				for j := range 120 {
					value := map[string]any{"episode_index": ids[start+j], "count": 2}
					if kind == extractiondb.Events {
						value["text"] = name
					}
					history = append(history, value)
				}
				if kind == extractiondb.Events {
					row["mentions"] = history
				} else {
					row["importance_metrics"] = map[string]any{"episode_mentions": history}
				}
				return row
			}); err != nil {
				return err
			}
		}
		return publish(extractiondb.Terms, map[string]any{"processed_up_to_episode_index": strconv.Itoa(size)}, size*665/2000, func(i int) any {
			start := i % (size - 23)
			facts := make([]map[string]string, 0, 24)
			for j := range 24 {
				facts = append(facts, map[string]string{"episode_index": ids[start+j], "text": fmt.Sprintf("用語の合成事実%d。", j+1)})
			}
			return map[string]any{"term": fmt.Sprintf("合成用語%05d", i), "category_history": []map[string]string{{"episode_index": ids[start], "category": "place"}}, "description_facts": facts}
		})
	})
	if err != nil {
		b.Fatal(err)
	}

	return f
}
