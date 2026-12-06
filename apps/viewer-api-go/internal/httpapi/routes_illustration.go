package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/application/illustration"
	"narou-viewer/apps/viewer-api-go/internal/memos"
)

const illustrationPlanTimeout = 90 * time.Second

func (s *Server) handleIllustration(w http.ResponseWriter, r *http.Request, novel string, parts []string) {
	episode := trimPathValue(parts[0])
	if !isDigits(episode) || !memos.ValidNovelID(novel) || s.illustration == nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if len(parts) == 3 && parts[2] == "plan" {
		if !methodOnly(w, r, http.MethodPost) {
			return
		}
		extendStreamingWriteDeadline(w)
		ctx, cancel := context.WithTimeout(r.Context(), illustrationPlanTimeout)
		defer cancel()
		result, err := s.illustration.Prepare(ctx, novel, episode)
		writeIllustrationResult(w, result, err)
		return
	}
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		result, err := s.illustration.Current(r.Context(), novel, episode)
		writeIllustrationResult(w, result, err)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 48<<10)
		input, ok := decodeJSONOrBadRequest[illustration.ImageRequest](w, r)
		if !ok {
			return
		}
		extendStreamingWriteDeadline(w)
		// Paid image generation should finish saving even if the browser leaves.
		ctx, cancel := context.WithTimeout(s.ctx, 135*time.Second)
		defer cancel()
		result, err := s.illustration.Generate(ctx, novel, episode, input)
		writeIllustrationResult(w, result, err)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}

func writeIllustrationResult(w http.ResponseWriter, result any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, result)
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "対象の話が見つかりません。")
	case errors.Is(err, illustration.ErrBusy), errors.Is(err, illustration.ErrExists):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, illustration.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, illustration.ErrDraft), errors.Is(err, illustration.ErrStyle), errors.Is(err, illustration.ErrMemoLimit), errors.Is(err, illustration.ErrNoText):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, illustration.ErrPlan), errors.Is(err, illustration.ErrImage):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		log.Print("episode illustration: processing failed")
		writeError(w, http.StatusInternalServerError, "挿絵の処理に失敗しました。")
	}
}
