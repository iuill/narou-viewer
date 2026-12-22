package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/publications"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func (s *Server) handlePublications(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodGet) {
		return
	}
	if !s.ensureNovelExists(w, r, novelID) {
		return
	}
	result, err := s.publications.Get(novelID)
	writeResult(w, result, err)
}

func (s *Server) handlePublicationEntries(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodPost) {
		return
	}
	if !s.ensureNovelExists(w, r, novelID) {
		return
	}
	body, ok := decodeJSONOrBadRequest[publications.EntryInput](w, r)
	if !ok {
		return
	}
	result, err := s.publications.CreateEntryWithGoogleBooksAPIKeyResolver(r.Context(), novelID, body, s.googleBooksAPIKeyResolverForPublicationLookup())
	s.writePublicationMutationResult(w, result, err)
}

func (s *Server) handlePublicationEntry(w http.ResponseWriter, r *http.Request, novelID string, entryID string) {
	if !methodOnly(w, r, http.MethodPut) {
		return
	}
	if !s.ensureNovelExists(w, r, novelID) {
		return
	}
	body, ok := decodeJSONOrBadRequest[publications.EntryInput](w, r)
	if !ok {
		return
	}
	result, err := s.publications.PutEntryWithGoogleBooksAPIKeyResolver(r.Context(), novelID, strings.TrimSpace(entryID), body, s.googleBooksAPIKeyResolverForPublicationLookup())
	s.writePublicationMutationResult(w, result, err)
}

func (s *Server) handlePublicationDisplayTitle(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodPut) || !s.ensureNovelExists(w, r, novelID) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	body, ok := decodeJSONOrBadRequest[struct {
		DisplayTitle *string `json:"displayTitle"`
	}](w, r)
	if !ok {
		return
	}
	if body.DisplayTitle == nil || len([]rune(*body.DisplayTitle)) > 500 || strings.ContainsAny(*body.DisplayTitle, "\r\n") {
		writeError(w, http.StatusBadRequest, "表示タイトルは500文字以内の1行で指定してください。")
		return
	}
	result, err := s.publications.SetDisplayTitle(novelID, *body.DisplayTitle)
	s.writePublicationMutationResult(w, result, err)
}

func (s *Server) handlePublicationDisplayCover(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodPut) {
		return
	}
	if !s.ensureNovelExists(w, r, novelID) {
		return
	}
	body, ok := decodeJSONOrBadRequest[publications.DisplayCoverInput](w, r)
	if !ok {
		return
	}
	result, err := s.publications.SetDisplayCover(novelID, body)
	s.writePublicationMutationResult(w, result, err)
}

func (s *Server) writePublicationMutationResult(w http.ResponseWriter, result publications.NovelPublications, err error) {
	if errors.Is(err, publications.ErrInvalidKind) {
		writeError(w, http.StatusBadRequest, "kind must be one of novel, comic.")
		return
	}
	if errors.Is(err, publications.ErrInvalidOverride) {
		writeError(w, http.StatusBadRequest, "mode must be one of none, isbn, disabled, visible.")
		return
	}
	if errors.Is(err, publications.ErrInvalidISBN13) {
		writeError(w, http.StatusBadRequest, "ISBN13 が正しくありません。13桁の ISBN を入力してください。")
		return
	}
	if errors.Is(err, publications.ErrManualCoverConflict) {
		writeError(w, http.StatusConflict, "両方の書籍に手動表紙があります。残す表紙を選び、もう一方の手動表紙を削除してから同じISBNに変更してください。")
		return
	}
	if errors.Is(err, publications.ErrInvalidEntry) {
		writeError(w, http.StatusBadRequest, "書籍情報が見つかりません。")
		return
	}
	if store.IsAIGenerationSettingsCryptoError(err) {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeResult(w, publications.ForDisplay(result), err)
}

func (s *Server) handlePublicationCover(w http.ResponseWriter, r *http.Request, novelID string) {
	w.Header().Set("Cache-Control", "no-store")
	if !methodOnly(w, r, http.MethodGet) {
		return
	}
	cover, err := s.publications.RegisteredCover(r.Context(), novelID, r.URL.Query().Get("isbn"))
	if errors.Is(err, publications.ErrCoverMissing) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, "表紙画像を取得できませんでした。")
		return
	}
	if seconds := int(time.Until(cover.Expires) / time.Second); seconds > 0 {
		w.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(seconds))
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(cover.Data)
}

func (s *Server) googleBooksAPIKeyResolverForPublicationLookup() publications.GoogleBooksAPIKeyResolver {
	return s.resolveGoogleBooksAPIKeyForPublicationLookup
}

func (s *Server) resolveGoogleBooksAPIKeyForPublicationLookup() (string, error) {
	if !publications.GoogleBooksEnabled() {
		return "", nil
	}
	if s == nil || s.publications == nil || s.stateStore == nil {
		return "", nil
	}
	apiKey, err := s.stateStore.ResolveGoogleBooksAPIKey()
	if err != nil {
		return "", err
	}
	return apiKey, nil
}

func (s *Server) ensureNovelExists(w http.ResponseWriter, r *http.Request, novelID string) bool {
	if s.library == nil {
		return true
	}
	exists, err := s.library.NovelExists(novelID)
	if err != nil {
		writeResult(w, nil, err)
		return false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Novel not found.")
		return false
	}
	return true
}

func (s *Server) handlePublicationCovers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !publications.OpenLibraryEnabled() {
		writeError(w, http.StatusConflict, "Open Library が無効です。")
		return
	}
	if r.Method == http.MethodGet {
		ids, err := s.publications.CoverISBNs()
		writeResult(w, map[string]any{"isbns": ids}, err)
		return
	}
	if !methodOnly(w, r, http.MethodPost) {
		return
	}
	body, ok := decodeJSONOrBadRequest[struct {
		ISBN string `json:"isbn13"`
	}](w, r)
	if !ok {
		return
	}
	count, err := s.publications.RefreshCover(r.Context(), body.ISBN)
	switch {
	case errors.Is(err, publications.ErrInvalidEntry):
		writeError(w, http.StatusNotFound, "対象の書籍情報がありません。")
	case errors.Is(err, publications.ErrCoverMissing):
		writeJSON(w, http.StatusOK, map[string]int{"updated": 0})
	case err != nil:
		writeError(w, http.StatusBadGateway, "表紙を更新できませんでした。")
	default:
		writeJSON(w, http.StatusOK, map[string]int{"updated": count})
	}
}

func (s *Server) handleManualCover(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodGet, http.MethodPut, http.MethodDelete) {
		return
	}
	q := r.URL.Query()
	if r.Method == http.MethodGet {
		data, err := s.publications.ManualCover(novelID, q.Get("id"), q.Get("size") == "thumbnail")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(data)
		return
	}
	if !s.ensureNovelExists(w, r, novelID) {
		return
	}
	var data []byte
	if r.Method == http.MethodPut {
		var err error
		data, err = io.ReadAll(http.MaxBytesReader(w, r.Body, publications.MaxManualCoverBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "画像は8 MiB以下にしてください。")
			return
		}
	}
	result, err := s.publications.SetManualCover(novelID, q.Get("entryId"), publications.Kind(q.Get("kind")), data, r.Method == http.MethodDelete)
	if errors.Is(err, publications.ErrInvalidCover) {
		writeError(w, http.StatusBadRequest, "1,600万画素以下のJPEG、PNG、WebP、GIFを指定してください。")
		return
	}
	s.writePublicationMutationResult(w, result, err)
}
