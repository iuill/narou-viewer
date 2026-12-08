package sites

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"narou-viewer/services/novel-fetcher/internal/fetcher"
	"narou-viewer/services/novel-fetcher/internal/model"
)

const referenceImageMaxBytes = 10 << 20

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
		paragraphs.Slice(max(0, paragraphs.Length()-20), goquery.ToEnd).Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
			href, _ := a.Attr("href")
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

func (f *KakuyomuReferenceFetcher) FetchImage(ctx context.Context, reference EpisodeReference, author string) (fetcher.BinaryResponse, error) {
	ctx = fetcher.WithoutRedirects(ctx)
	html, err := f.httpFetcher.FetchText(ctx, reference.SourceURL, f.policy)
	if err != nil {
		return fetcher.BinaryResponse{}, err
	}
	imageURL := kakuyomuReferenceImageURL(html, reference.SourceURL, author)
	if imageURL == "" {
		return fetcher.BinaryResponse{}, ErrReferenceImageNotFound
	}
	image, err := f.httpFetcher.FetchBytes(ctx, imageURL, f.policy)
	if err != nil {
		return fetcher.BinaryResponse{}, err
	}
	mediaType := http.DetectContentType(image.Bytes)
	switch mediaType {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		return fetcher.BinaryResponse{}, fmt.Errorf("unsupported reference image format")
	}
	if len(image.Bytes) > referenceImageMaxBytes {
		return fetcher.BinaryResponse{}, fmt.Errorf("reference image is too large")
	}
	return fetcher.BinaryResponse{Bytes: image.Bytes, ContentType: mediaType}, nil
}

func kakuyomuReferenceImageURL(html, sourceURL, author string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	profile, _, _ := strings.Cut(strings.TrimPrefix(sourceURL, "https://kakuyomu.jp"), "/news/")
	// The saved work has a display name, not an account ID. Match the note's
	// profile display name as a filter, not as proof of account ownership.
	_, name, alternate := strings.Cut(author, "／")
	if !alternate {
		name = author
	}
	name = strings.TrimSpace(name)
	nameMatches := doc.Find(`h1 a[href]`).FilterFunction(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		return (href == profile || href == "https://kakuyomu.jp"+profile) && name != "" && strings.TrimSpace(a.Text()) == name
	})
	if nameMatches.Length() == 0 {
		return ""
	}
	src, _ := doc.Find(`a[class*="ReadableUserNewsEntryBody_imageLink"] img`).First().Attr("src")
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "https" || u.Host != "cdn-static.kakuyomu.jp" || u.User != nil || !kakuyomuImagePath.MatchString(u.Path) {
		return ""
	}
	return "https://cdn-static.kakuyomu.jp" + u.Path
}
