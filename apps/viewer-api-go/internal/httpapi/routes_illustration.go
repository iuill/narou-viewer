package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/application/illustration"
	"narou-viewer/apps/viewer-api-go/internal/memos"
)

const coverPreviewTimeout = streamingWriteDeadline - 10*time.Second
const illustrationPlanTimeout = 90 * time.Second

func (s *Server) handleIllustration(w http.ResponseWriter, r *http.Request, novel string, parts []string) {
	episode := trimPathValue(parts[0])
	if !isDigits(episode) || !memos.ValidNovelID(novel) || s.illustration == nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	prepare, generate := s.illustration.Prepare, s.illustration.Generate
	suffix := strings.Join(parts[2:], "/")
	recap := suffix == "recap" || suffix == "recap/plan"
	if recap {
		prepare, generate = s.illustration.PrepareRecap, s.illustration.GenerateRecap
	}
	if suffix == "plan" || suffix == "recap/plan" || suffix == "paragraph/plan" {
		if !methodOnly(w, r, http.MethodPost) {
			return
		}
		extendStreamingWriteDeadline(w)
		ctx, cancel := context.WithTimeout(r.Context(), illustrationPlanTimeout)
		defer cancel()
		if suffix == "paragraph/plan" {
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			position, ok := decodeJSONOrBadRequest[memos.IllustrationPosition](w, r)
			if !ok {
				return
			}
			result, err := s.illustration.PrepareAt(ctx, novel, episode, position)
			writeIllustrationResult(w, result, err)
			return
		}
		result, err := prepare(ctx, novel, episode)
		writeIllustrationResult(w, result, err)
		return
	}
	if len(parts) != 2 && suffix != "recap" {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		if recap {
			result, err := s.illustration.Recap(r.Context(), novel, episode)
			writeIllustrationResult(w, result, err)
			return
		}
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
		result, err := generate(ctx, novel, episode, input)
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
	case errors.Is(err, illustration.ErrBusy), errors.Is(err, illustration.ErrExists), errors.Is(err, illustration.ErrRecapExists),
		errors.Is(err, illustration.ErrRecapSourceChanged), errors.Is(err, illustration.ErrRecapSaveTargetChanged):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, illustration.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, illustration.ErrCoverText), errors.Is(err, illustration.ErrPosition), errors.Is(err, illustration.ErrDraft), errors.Is(err, illustration.ErrStyle), errors.Is(err, illustration.ErrMemoLimit), errors.Is(err, illustration.ErrNoText), errors.Is(err, illustration.ErrNoPrevious), errors.Is(err, illustration.ErrPreviousText):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, illustration.ErrPlan), errors.Is(err, illustration.ErrImage):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		log.Print("episode illustration: processing failed")
		writeError(w, http.StatusInternalServerError, "挿絵の処理に失敗しました。")
	}
}

func (s *Server) handleCoverPreview(w http.ResponseWriter, r *http.Request, novelID string) {
	w.Header().Set("Cache-Control", "no-store")
	if !methodOnly(w, r, http.MethodPost) || !s.ensureNovelExists(w, r, novelID) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	input, ok := decodeJSONOrBadRequest[struct {
		Prompt     string `json:"prompt"`
		UseOpening bool   `json:"useOpening"`
	}](w, r)
	if !ok {
		return
	}
	extendStreamingWriteDeadline(w)
	ctx, cancel := context.WithTimeout(r.Context(), coverPreviewTimeout)
	defer cancel()
	result, err := s.illustration.GenerateCover(ctx, novelID, input.Prompt, input.UseOpening)
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
			message := "表紙の生成が時間切れになりました。"
			if input.UseOpening {
				message += "「冒頭の最大5話から題材を選ぶ」をオフにして背景の説明を入力するか、応答の速いモデルをお試しください。"
			} else {
				message += "応答の速い画像生成モデルをお試しください。"
			}
			writeError(w, http.StatusGatewayTimeout, message)
		case errors.Is(err, illustration.ErrBusy):
			writeError(w, http.StatusConflict, "この作品のAI処理が進行中です。完了後に表紙を生成してください。")
		case errors.Is(err, illustration.ErrPlan):
			writeError(w, http.StatusBadGateway, "冒頭の本文から表紙の情景案を作れませんでした。")
		case errors.Is(err, illustration.ErrImage):
			writeError(w, http.StatusBadGateway, "表紙を生成できませんでした。")
		case errors.Is(err, illustration.ErrDraft):
			writeError(w, http.StatusUnprocessableEntity, "説明は2,000文字以内で入力してください。冒頭の本文を使わない場合は説明が必要です。")
		case errors.Is(err, illustration.ErrUnavailable), errors.Is(err, illustration.ErrCoverText):
			writeIllustrationResult(w, nil, err)
		default:
			writeError(w, http.StatusInternalServerError, "表紙の処理に失敗しました。")
		}
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", result.MIME)
	w.Write(result.Bytes)
}
