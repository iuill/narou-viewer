package sites

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"narou-viewer/services/novel-fetcher/internal/fetcher"
	"narou-viewer/services/novel-fetcher/internal/model"
)

var (
	kakuyomuNewsPath          = regexp.MustCompile(`^/users/[A-Za-z0-9_-]+/news/([0-9]+)$`)
	kakuyomuImagePath         = regexp.MustCompile(`^/image/[A-Za-z0-9_-]+$`)
	ErrReferenceImageNotFound = errors.New("reference image was not found")
)

type EpisodeReference struct {
	ID        string `json:"id"`
	SourceURL string `json:"sourceUrl"`
}

// KakuyomuReferences uses only the tail of the saved episode. Kakuyomu does
// not provide a separate afterword in the episode format we currently store.
func KakuyomuReferences(episode model.CanonicalEpisode) []EpisodeReference {
	result := []EpisodeReference{}
	seen := map[string]bool{}
	for _, block := range episode.Blocks {
		if block.Section != "body" || block.Type != "html" {
			continue
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(block.HTML))
		if err != nil {
			continue
		}
		paragraphs := doc.Find("p").FilterFunction(func(_ int, p *goquery.Selection) bool {
			return strings.TrimSpace(p.Text()) != "" || p.Find("a[href]").Length() > 0
		})
		add := func(href string) bool {
			u, err := url.Parse(strings.TrimSpace(href))
			if err != nil {
				return true
			}
			u = (&url.URL{Scheme: "https", Host: "kakuyomu.jp"}).ResolveReference(u)
			match := kakuyomuNewsPath.FindStringSubmatch(u.Path)
			if u.Scheme == "https" && u.Host == "kakuyomu.jp" && u.User == nil && len(match) > 0 && !seen[match[1]] {
				seen[match[1]] = true
				result = append(result, EpisodeReference{ID: match[1], SourceURL: "https://kakuyomu.jp" + u.Path})
			}
			return len(result) < 3
		}
		paragraphs.Slice(max(0, paragraphs.Length()-20), goquery.ToEnd).EachWithBreak(func(_ int, p *goquery.Selection) bool {
			links := p.Find("a[href]")
			if links.Length() == 0 {
				if text := strings.TrimSpace(p.Text()); strings.HasPrefix(text, "https://") {
					return add(text)
				}
			}
			links.EachWithBreak(func(_ int, a *goquery.Selection) bool {
				href, _ := a.Attr("href")
				return add(href)
			})
			return len(result) < 3
		})
		if len(result) == 3 {
			break
		}
	}
	return result
}

type referenceHTTPFetcher interface {
	FetchText(context.Context, string, fetcher.FetchPolicy) (string, error)
	FetchBytes(context.Context, string, fetcher.FetchPolicy) (fetcher.BinaryResponse, error)
}

type KakuyomuReferenceFetcher struct {
	httpFetcher referenceHTTPFetcher
	policy      fetcher.FetchPolicy
}

func NewKakuyomuReferenceFetcher(httpFetcher *fetcher.HTTPFetcher, policy fetcher.FetchPolicy) *KakuyomuReferenceFetcher {
	return &KakuyomuReferenceFetcher{httpFetcher: httpFetcher, policy: policy}
}

func (f *KakuyomuReferenceFetcher) FetchImage(ctx context.Context, reference EpisodeReference) (fetcher.BinaryResponse, error) {
	policy := f.policy
	policy.DisallowRedirects = true
	html, err := f.httpFetcher.FetchText(ctx, reference.SourceURL, policy)
	if err != nil {
		return fetcher.BinaryResponse{}, err
	}
	imageURL := kakuyomuReferenceImageURL(html)
	if imageURL == "" {
		return fetcher.BinaryResponse{}, ErrReferenceImageNotFound
	}
	image, err := f.httpFetcher.FetchBytes(ctx, imageURL, policy)
	if err != nil {
		return fetcher.BinaryResponse{}, err
	}
	mediaType := http.DetectContentType(image.Bytes)
	switch mediaType {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		return fetcher.BinaryResponse{}, errors.New("unsupported reference image format")
	}
	return fetcher.BinaryResponse{Bytes: image.Bytes, ContentType: mediaType}, nil
}

func kakuyomuReferenceImageURL(html string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	src, _ := doc.Find(`a[class*="ReadableUserNewsEntryBody_imageLink"] img`).First().Attr("src")
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "https" || u.Host != "cdn-static.kakuyomu.jp" || u.User != nil || !kakuyomuImagePath.MatchString(u.Path) {
		return ""
	}
	return "https://cdn-static.kakuyomu.jp" + u.Path
}
