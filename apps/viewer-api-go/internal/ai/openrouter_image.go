package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const MaxGeneratedImageBytes = 10 << 20

type GeneratedImage struct {
	Bytes []byte
	MIME  string
	Usage ChatResult
}

// GenerateOpenRouterImage requests one inline image. Paid requests are never
// automatically retried, and remote URLs from the provider are never fetched.
func GenerateOpenRouterImage(ctx context.Context, config OpenRouterConfig, prompt string) (GeneratedImage, error) {
	base, err := openRouterAPIBaseURL()
	if err != nil {
		return GeneratedImage{}, err
	}
	if strings.TrimSpace(config.APIKey) == "" || strings.TrimSpace(config.ModelID) == "" || strings.TrimSpace(prompt) == "" {
		return GeneratedImage{}, errors.New("image model, API key and prompt are required")
	}
	payload := map[string]any{
		"model": config.ModelID, "prompt": prompt, "n": 1, "response_format": "b64_json",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return GeneratedImage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/images", bytes.NewReader(body))
	if err != nil {
		return GeneratedImage{}, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("authorization", "Bearer "+strings.TrimSpace(config.APIKey))
	req.Header.Set("http-referer", openRouterHTTPReferer())
	req.Header.Set("x-openrouter-title", openRouterAppTitle())
	client := &http.Client{
		Timeout:       2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(req)
	if err != nil {
		return GeneratedImage{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return GeneratedImage{}, fmt.Errorf("OpenRouter image request returned HTTP %d", response.StatusCode)
	}
	const maxJSON = 15 << 20
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxJSON+1))
	if err != nil {
		return GeneratedImage{}, err
	}
	if len(raw) > maxJSON {
		return GeneratedImage{}, errors.New("image response exceeds the size limit")
	}
	var result struct {
		Data []struct {
			Base64 string `json:"b64_json"`
			MIME   string `json:"media_type"`
		} `json:"data"`
		Usage struct {
			Input  int     `json:"prompt_tokens"`
			Output int     `json:"completion_tokens"`
			Total  int     `json:"total_tokens"`
			Cost   float64 `json:"cost"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return GeneratedImage{}, err
	}
	image := GeneratedImage{Usage: ChatResult{
		InputTokens: result.Usage.Input, OutputTokens: result.Usage.Output,
		TotalTokens: totalTokens(result.Usage.Total, result.Usage.Input, result.Usage.Output), Cost: result.Usage.Cost,
	}}
	if len(result.Data) != 1 || len(result.Data[0].Base64) > base64.StdEncoding.EncodedLen(MaxGeneratedImageBytes) {
		return image, errors.New("expected one image within the size limit")
	}
	data, err := base64.StdEncoding.DecodeString(result.Data[0].Base64)
	if err != nil || len(data) == 0 || len(data) > MaxGeneratedImageBytes {
		return image, errors.New("invalid inline image")
	}
	mime := http.DetectContentType(data)
	if (mime != "image/png" && mime != "image/jpeg" && mime != "image/webp") ||
		(result.Data[0].MIME != "" && result.Data[0].MIME != mime) {
		return image, errors.New("unsupported image format")
	}
	image.Bytes, image.MIME = data, mime
	return image, nil
}

// EstimateOpenRouterImageUSD reports a per-image range only when every routing
// endpoint lists a flat price per generated image.
func EstimateOpenRouterImageUSD(ctx context.Context, model string) (minimum, maximum float64, ok bool) {
	base, err := openRouterAPIBaseURL()
	owner, name, split := strings.Cut(model, "/")
	if err != nil || !split || owner == "" || name == "" || strings.Contains(name, "/") || owner == "." || owner == ".." || name == "." || name == ".." {
		return 0, 0, false
	}
	endpoint := base + "/images/models/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/endpoints"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, false
	}
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return 0, 0, false
	}
	defer response.Body.Close()
	var result struct {
		Endpoints []struct {
			Pricing []struct {
				Billable string   `json:"billable"`
				Unit     string   `json:"unit"`
				Variant  string   `json:"variant"`
				Cost     *float64 `json:"cost_usd"`
			} `json:"pricing"`
		} `json:"endpoints"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 256<<10)).Decode(&result) != nil || len(result.Endpoints) == 0 {
		return 0, 0, false
	}
	for i, e := range result.Endpoints {
		if len(e.Pricing) != 1 {
			return 0, 0, false
		}
		price := e.Pricing[0]
		if price.Unit != "image" || price.Billable != "output_image" || price.Variant != "" || price.Cost == nil || *price.Cost < 0 {
			return 0, 0, false
		}
		if i == 0 {
			minimum, maximum = *price.Cost, *price.Cost
		} else {
			minimum, maximum = min(minimum, *price.Cost), max(maximum, *price.Cost)
		}
	}
	return minimum, maximum, true
}
