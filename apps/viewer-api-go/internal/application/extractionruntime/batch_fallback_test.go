package extractionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

const validFallbackBatchOutput = `{"processedUpToEpisodeIndex":"ep1","newCharacters":[],"characterUpdates":[],"mergeProposals":[],"unresolvedMentions":[],"terms":[]}`
const termFallbackBatchOutput = `{"processedUpToEpisodeIndex":"ep1","newCharacters":[],"characterUpdates":[],"mergeProposals":[],"unresolvedMentions":[],"terms":[{"term":"合成用語","reading":null,"category":{"value":"item","episodeIndex":"ep1"},"descriptionHistory":[{"text":"合成用の説明","episodeIndex":"ep1"}]}]}`

func runFallbackTestBatch(t *testing.T, ctx context.Context, complete func(http.ResponseWriter, *http.Request, string), fallback2 ...string) (extractionBatchResult, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			http.NotFound(w, r)
			return
		}
		var payload struct {
			Model          string         `json:"model"`
			Temperature    *float64       `json:"temperature"`
			ResponseFormat map[string]any `json:"response_format"`
			Provider       map[string]any `json:"provider"`
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil || payload.ResponseFormat["type"] != "json_schema" || payload.Provider["require_parameters"] != true {
			t.Error("completion request did not require JSON schema")
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if payload.Temperature == nil || *payload.Temperature != 0.2 {
			t.Errorf("model %s must use temperature 0.2, got %v", payload.Model, payload.Temperature)
		}
		complete(w, r, payload.Model)
	}))
	defer server.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", server.URL)
	runtime := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	config := &store.ResolvedAIGenerationConfig{APIKey: "sk-test", ModelID: "test/main", ExtractionFallbackModelID: "test/fallback"}
	if len(fallback2) > 0 {
		config.ExtractionFallbackModel2ID = fallback2[0]
	}
	batch := extractionBatch{BatchIndex: 1, BatchCount: 1, EpisodeIndexes: []string{"20"}, Chunks: []extractionChunk{{EpisodeIndex: "20", Text: "合成本文"}}}
	return runtime.GenerateBatch(ctx, appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "20"}, appextraction.GenerationSeed{}, batch)
}

func writeFallbackTestOutput(w http.ResponseWriter, output string) {
	_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":10,"completion_tokens":7,"total_tokens":17,"cost":0.01}}`, output)
}

func TestExtractionFallbackStartsOnFirstFailureAndCancelsLosingRequest(t *testing.T) {
	for _, failure := range []string{"invalid output", "client timeout", "gateway timeout"} {
		t.Run(failure, func(t *testing.T) {
			t.Setenv("OPENROUTER_REQUEST_TIMEOUT_SECONDS", "1")
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			mainStarted := make(chan struct{})
			mainCanceled := make(chan struct{})
			var mainCalls, fallbackCalls atomic.Int32
			result, err := runFallbackTestBatch(t, ctx, func(w http.ResponseWriter, request *http.Request, model string) {
				switch model {
				case "test/main":
					if mainCalls.Add(1) == 1 {
						switch failure {
						case "client timeout":
							<-request.Context().Done()
						case "gateway timeout":
							w.WriteHeader(http.StatusGatewayTimeout)
						default:
							writeFallbackTestOutput(w, `{"processedUpToEpisodeIndex":"ep1","newCharacters":[]}`)
						}
						return
					}
					close(mainStarted)
					<-request.Context().Done()
					close(mainCanceled)
				case "test/fallback":
					fallbackCalls.Add(1)
					// A serial retry would time out before this branch starts.
					select {
					case <-mainStarted:
						writeFallbackTestOutput(w, termFallbackBatchOutput)
					case <-request.Context().Done():
					}
				default:
					t.Errorf("unexpected model: %s", model)
				}
			})
			if err != nil || mainCalls.Load() != 2 || fallbackCalls.Load() != 1 {
				t.Fatalf("batch did not recover on parallel retry: main=%d fallback=%d err=%v", mainCalls.Load(), fallbackCalls.Load(), err)
			}
			select {
			case <-mainCanceled:
			default:
				t.Fatal("main retry was not canceled")
			}
			if len(result.Delta.Terms) != 1 || result.Delta.Terms[0].Term != "合成用語" {
				t.Fatalf("fallback delta was not selected: %+v", result.Delta)
			}
			var kinds []string
			for _, usage := range result.AppendUsage(nil) {
				kinds = append(kinds, usage.Kind)
			}
			if !reflect.DeepEqual(kinds, []string{"extraction_batch", "extraction_batch_retry", "extraction_batch_fallback"}) || result.RetryUsage[1].TotalTokens != 17 || result.RetryUsage[1].Cost != 0.01 {
				t.Fatalf("usage did not distinguish attempts: %+v", result.AppendUsage(nil))
			}
		})
	}
}

func TestExtractionFallbackWaitsForValidOutputFromEitherBranch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var mainCalls atomic.Int32
	fallbackFinished := make(chan struct{})
	result, err := runFallbackTestBatch(t, ctx, func(w http.ResponseWriter, request *http.Request, model string) {
		switch model {
		case "test/main":
			if mainCalls.Add(1) == 1 {
				writeFallbackTestOutput(w, "invalid")
				return
			}
			select {
			case <-fallbackFinished:
				writeFallbackTestOutput(w, termFallbackBatchOutput)
			case <-request.Context().Done():
			}
		case "test/fallback":
			writeFallbackTestOutput(w, `{"processedUpToEpisodeIndex":"ep1","newCharacters":[],"characterUpdates":[],"mergeProposals":[],"unresolvedMentions":[{"mention":"合成人物","episodeIndex":"99","reason":"候補不明"}],"terms":[]}`)
			close(fallbackFinished)
		}
	})
	if err != nil || len(result.Delta.Terms) != 1 || len(result.RetryUsage) != 2 || result.RetryUsage[0].ExtractionAttempt.Outcome != "adopted" {
		t.Fatalf("main should win despite fallback output: result=%+v err=%v", result, err)
	}
}

func TestExtractionFallbackDoesNotSendAlternateForOtherOutcomes(t *testing.T) {
	for _, outcome := range []string{"success", "auth error", "rate limit", "canceled", "both invalid"} {
		t.Run(outcome, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var mainCalls, fallbackCalls atomic.Int32
			result, err := runFallbackTestBatch(t, ctx, func(w http.ResponseWriter, request *http.Request, model string) {
				if model == "test/fallback" {
					fallbackCalls.Add(1)
					writeFallbackTestOutput(w, "invalid")
					return
				}
				count := mainCalls.Add(1)
				switch outcome {
				case "success":
					writeFallbackTestOutput(w, validFallbackBatchOutput)
				case "auth error":
					w.WriteHeader(http.StatusUnauthorized)
				case "rate limit":
					if count == 1 {
						w.WriteHeader(http.StatusTooManyRequests)
					} else {
						writeFallbackTestOutput(w, validFallbackBatchOutput)
					}
				case "canceled":
					cancel()
					<-request.Context().Done()
				case "both invalid":
					writeFallbackTestOutput(w, "invalid")
				}
			})
			wantMain, wantFallback := int32(1), int32(0)
			if outcome == "rate limit" || outcome == "both invalid" {
				wantMain = 2
			}
			if outcome == "both invalid" {
				wantFallback = 1
			}
			wantErr := outcome != "success" && outcome != "rate limit"
			if mainCalls.Load() != wantMain || fallbackCalls.Load() != wantFallback || (err != nil) != wantErr {
				t.Fatalf("main=%d fallback=%d usage=%+v err=%v", mainCalls.Load(), fallbackCalls.Load(), result.AppendUsage(nil), err)
			}
			if outcome == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("want cancellation, got %v", err)
			}
		})
	}
}

func TestExtractionFallbackTwoModelsParallelAndRecordOutcomes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mainStarted, fallback1Started := make(chan struct{}), make(chan struct{})
	var mainCalls atomic.Int32
	result, err := runFallbackTestBatch(t, ctx, func(w http.ResponseWriter, request *http.Request, model string) {
		switch model {
		case "test/main":
			if mainCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusGatewayTimeout)
				return
			}
			close(mainStarted)
			<-request.Context().Done()
		case "test/fallback":
			close(fallback1Started)
			<-request.Context().Done()
		case "test/fallback-2":
			for _, started := range []chan struct{}{mainStarted, fallback1Started} {
				select {
				case <-started:
				case <-request.Context().Done():
					return
				}
			}
			writeFallbackTestOutput(w, termFallbackBatchOutput)
		default:
			t.Errorf("unexpected model: %s", model)
		}
	}, "test/fallback-2")
	if err != nil || len(result.Delta.Terms) != 1 {
		t.Fatalf("second fallback should win: result=%+v err=%v", result, err)
	}
	usages := result.AppendUsage(nil)
	wantModels := []string{"test/main", "test/main", "test/fallback", "test/fallback-2"}
	wantOutcomes := []string{"timeout", "canceled", "canceled", "adopted"}
	if len(usages) != len(wantModels) {
		t.Fatalf("expected four logged requests: %+v", usages)
	}
	for index, usage := range usages {
		attempt := usage.ExtractionAttempt
		if attempt == nil || attempt.ModelID != wantModels[index] || attempt.Outcome != wantOutcomes[index] ||
			attempt.BatchIndex != 1 || attempt.CostReported != (index == 3) || attempt.ElapsedMs < 0 {
			t.Fatalf("request %d logged incorrectly: %+v", index, attempt)
		}
	}
	if usages[3].Kind != "extraction_batch_fallback_2" || usages[3].Cost != 0.01 {
		t.Fatalf("second fallback usage = %+v", usages[3])
	}
}

func TestExtractionFallbackPreservesPrimaryJSONMode(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(fmt.Sprintf("invalid=%v", invalid), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var primaryCalls, altCalls atomic.Int32
			retryStarted := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodGet {
					http.NotFound(w, request)
					return
				}
				var body struct {
					Model  string `json:"model"`
					Format struct {
						Type string `json:"type"`
					} `json:"response_format"`
				}
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				if body.Model == "test/alternate" {
					altCalls.Add(1)
					if body.Format.Type != "json_schema" {
						t.Errorf("alternate must still require strict schema: %s", body.Format.Type)
					}
					select {
					case <-retryStarted:
						writeFallbackTestOutput(w, termFallbackBatchOutput)
					case <-request.Context().Done():
					}
					return
				}
				if primaryCalls.Add(1) == 1 {
					if body.Format.Type != "json_schema" {
						t.Errorf("first primary was not strict: %s", body.Format.Type)
					}
					w.WriteHeader(http.StatusNotFound)
					_, _ = fmt.Fprint(w, `{"error":{"message":"No endpoints found that can handle the requested parameters"}}`)
					return
				}
				if body.Format.Type != "json_object" {
					t.Errorf("primary did not keep JSON mode: %s", body.Format.Type)
				}
				switch {
				case !invalid:
					writeFallbackTestOutput(w, termFallbackBatchOutput)
				case primaryCalls.Load() == 2:
					writeFallbackTestOutput(w, "invalid")
				default:
					close(retryStarted)
					<-request.Context().Done()
				}
			}))
			defer server.Close()
			t.Setenv("OPENROUTER_API_BASE_URL", server.URL)
			runtime := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
			config := &store.ResolvedAIGenerationConfig{APIKey: "sk-test", ModelID: "test/main", ExtractionFallbackModelID: "test/alternate"}
			batch := extractionBatch{BatchIndex: 1, BatchCount: 1, EpisodeIndexes: []string{"1"}, Chunks: []extractionChunk{{EpisodeIndex: "1", Text: "合成本文"}}}
			result, err := runtime.GenerateBatch(ctx, appextraction.GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1"}, appextraction.GenerationSeed{}, batch)
			wantMain, wantAlt := int32(2), int32(0)
			if invalid {
				wantMain, wantAlt = 3, 1
			}
			if err != nil || primaryCalls.Load() != wantMain || altCalls.Load() != wantAlt || len(result.Delta.Terms) != 1 {
				t.Fatalf("primary=%d alternate=%d result=%+v err=%v", primaryCalls.Load(), altCalls.Load(), result, err)
			}
			usage := result.AppendUsage(nil)
			if usage[0].ExtractionAttempt.Outcome != "unsupported_schema" || usage[1].Kind != "extraction_batch_json_mode" ||
				usage[len(usage)-1].ExtractionAttempt.Outcome != "adopted" {
				t.Fatalf("unexpected schema-routing usage: %+v", usage)
			}
		})
	}
}

func TestExtractionDetailTemperatureUsesEachModelMetadata(t *testing.T) {
	metadata := map[string]string{
		"test/primary-options":        `,"supported_parameters":["structured_outputs"]`,
		"test/fallback-options":       `,"supported_parameters":["structured_outputs","temperature"]`,
		"test/fallback-empty-options": `,"supported_parameters":[]`,
		"test/unknown-options":        "",
	}
	wantTemperature := map[string]bool{
		"test/primary-options":        false,
		"test/fallback-options":       true,
		"test/fallback-empty-options": false,
		"test/unknown-options":        true,
	}
	for model, want := range wantTemperature {
		t.Run(model, func(t *testing.T) {
			var primaryCalls, successfulCalls atomic.Int32
			primaryRetried := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					id := r.URL.Query().Get("q")
					if id == "test/retry-primary-options" {
						_, _ = fmt.Fprintf(w, `{"data":[{"id":%q,"supported_parameters":["structured_outputs"]}]}`, id)
						return
					}
					if id == "test/primary-options" && r.URL.Query().Get("providers") != "example-provider" {
						t.Error("primary metadata lookup must use the configured provider order")
					}
					_, _ = fmt.Fprintf(w, `{"data":[{"id":%q%s}]}`, id, metadata[id])
					return
				}
				var body struct {
					Model          string          `json:"model"`
					Temperature    json.RawMessage `json:"temperature"`
					ResponseFormat struct {
						Type   string `json:"type"`
						Schema struct {
							Strict bool `json:"strict"`
						} `json:"json_schema"`
					} `json:"response_format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				if body.ResponseFormat.Type != "json_schema" || !body.ResponseFormat.Schema.Strict {
					t.Error("completion request must use strict JSON Schema")
				}
				if body.Model == "test/retry-primary-options" {
					if len(body.Temperature) != 0 {
						t.Errorf("primary sent unexpected temperature: %s", body.Temperature)
					}
					if primaryCalls.Add(1) == 1 {
						writeFallbackTestOutput(w, "invalid")
					} else {
						close(primaryRetried)
						<-r.Context().Done()
					}
					return
				}
				if body.Model != model {
					t.Errorf("unexpected model: %s", body.Model)
				}
				wantValue := ""
				if want {
					wantValue = "0.2"
				}
				if string(body.Temperature) != wantValue {
					t.Errorf("temperature = %q, want %q", body.Temperature, wantValue)
				}
				if model != "test/primary-options" {
					select {
					case <-primaryRetried:
					case <-r.Context().Done():
						return
					}
				}
				successfulCalls.Add(1)
				writeFallbackTestOutput(w, validFallbackBatchOutput)
			}))
			defer server.Close()
			t.Setenv("OPENROUTER_API_BASE_URL", server.URL)
			runtime := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
			config := &store.ResolvedAIGenerationConfig{APIKey: "synthetic-model-metadata-key", ModelID: "test/retry-primary-options", ExtractionFallbackModelID: model}
			if model == "test/primary-options" {
				config.ModelID, config.ExtractionFallbackModelID = model, ""
				config.ProviderOrder = []string{"example-provider"}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			batch := extractionBatch{BatchIndex: 1, BatchCount: 1, EpisodeIndexes: []string{"1"}, Chunks: []extractionChunk{{EpisodeIndex: "1", Text: "合成本文"}}}
			if _, err := runtime.GenerateBatch(ctx, appextraction.GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1"}, appextraction.GenerationSeed{}, batch); err != nil || successfulCalls.Load() != 1 {
				t.Fatalf("successful requests=%d, err=%v", successfulCalls.Load(), err)
			}
		})
	}
}
