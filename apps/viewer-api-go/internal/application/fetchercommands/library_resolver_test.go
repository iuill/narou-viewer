package fetchercommands

import (
	"errors"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/fetchertest"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

func TestLibraryWorkIDResolverBranches(t *testing.T) {
	if workID, ok, err := (LibraryWorkIDResolver{}).FetcherWorkID("novel"); !errors.Is(err, ErrWorkIDResolverUnavailable) || ok || workID != "" {
		t.Fatalf("nil resolver should report unavailable: workID=%q ok=%v err=%v", workID, ok, err)
	}
	emptyLibrary := library.NewServiceWithFetcher(t.TempDir(), fetchertest.Library{})
	if workID, ok, err := NewLibraryWorkIDResolver(emptyLibrary).FetcherWorkID("missing"); err != nil || ok || workID != "" {
		t.Fatalf("empty library should report missing work: workID=%q ok=%v err=%v", workID, ok, err)
	}

	fixtureLibrary := library.NewServiceWithFetcher(t.TempDir(), fetchertest.Library{Works: []fetcher.LibraryWork{{ID: 7, Site: "syosetu", SiteWorkID: "n1234"}}})
	novelID := library.NovelID(library.Work{ID: 7, Site: "syosetu", SiteWorkID: "n1234"})
	if workID, ok, err := NewLibraryWorkIDResolver(fixtureLibrary).FetcherWorkID(novelID); err != nil || !ok || workID != "7" {
		t.Fatalf("fixture library resolver should return fetcher work ID: workID=%q ok=%v err=%v", workID, ok, err)
	}
}
