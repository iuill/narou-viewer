package ai

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenerateOpenRouterImageRejectsNonInlineOrUnsafeOutputs(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	imageBase64 := base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	var jpegBytes bytes.Buffer
	if err := jpeg.Encode(&jpegBytes, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	jpegBase64 := base64.StdEncoding.EncodeToString(jpegBytes.Bytes())
	for _, tt := range []struct {
		name, content string
		wantMIME      string
	}{
		{"valid", `{"data":[{"b64_json":"` + imageBase64 + `","media_type":"image/png"}]}`, "image/png"},
		{"external URL", `{"data":[{"url":"https://example.invalid/untrusted.png"}]}`, ""},
		{"type mismatch", `{"data":[{"b64_json":"` + imageBase64 + `","media_type":"image/jpeg"}]}`, "image/png"},
		{"JPEG alias", `{"data":[{"b64_json":"` + jpegBase64 + `","media_type":"image/jpg"}]}`, "image/jpeg"},
		{"SVG", `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString([]byte("<svg/>")) + `","media_type":"image/svg+xml"}]}`, ""},
		{"bad base64", `{"data":[{"b64_json":"???"}]}`, ""},
		{"empty", `{"data":[]}`, ""},
		{"bad JSON", "{", ""},
		{"oversized", strings.Repeat("x", (15<<20)+1), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.content))
			}))
			defer provider.Close()
			t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
			got, err := GenerateOpenRouterImage(t.Context(), OpenRouterConfig{APIKey: "test", ModelID: "fixture/image"}, "合成の地図", "")
			if (err != nil) != (tt.wantMIME == "") || got.MIME != tt.wantMIME {
				t.Fatalf("MIME = %q, error = %v", got.MIME, err)
			}
		})
	}
	if _, err := GenerateOpenRouterImage(t.Context(), OpenRouterConfig{}, "", ""); err == nil {
		t.Fatal("missing configuration was accepted")
	}
}

func TestEstimateOpenRouterImageUSDRequiresFlatPublishedPrices(t *testing.T) {
	type price struct {
		Billable string  `json:"billable"`
		Unit     string  `json:"unit"`
		Cost     float64 `json:"cost_usd"`
	}
	for _, tt := range []struct {
		name      string
		prices    [][]price
		low, high float64
		ok        bool
	}{
		{"flat", [][]price{{{"output_image", "image", 0.02}}, {{"output_image", "image", 0.05}}}, 0.02, 0.05, true},
		{"token billing", [][]price{{{"output_image", "token", 0.01}}}, 0, 0, false},
		{"missing prices", [][]price{{}}, 0, 0, false},
		{"no endpoints", nil, 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/images/models/fixture/map/endpoints" {
					t.Error("incorrect model catalog route")
				}
				endpoints := []map[string]any{}
				for _, prices := range tt.prices {
					endpoints = append(endpoints, map[string]any{"pricing": prices})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"endpoints": endpoints})
			}))
			defer provider.Close()
			t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
			minimum, maximum, ok := EstimateOpenRouterImageUSD(t.Context(), "fixture/map")
			if minimum != tt.low || maximum != tt.high || ok != tt.ok {
				t.Fatalf("estimate %v %v %v", minimum, maximum, ok)
			}
		})
	}
	if _, _, ok := EstimateOpenRouterImageUSD(t.Context(), "invalid"); ok {
		t.Fatal("accepted invalid model path")
	}
}
