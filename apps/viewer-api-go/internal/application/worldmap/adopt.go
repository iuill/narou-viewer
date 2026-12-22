package worldmap

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
)

type Adoption struct {
	MemoID          string `json:"memoId"`
	ExpectedVersion int    `json:"expectedVersion"`
	IncludePlaces   bool   `json:"includePlaces"`
}

type MemoConflict struct{ Current memos.Memo }

func (*MemoConflict) Error() string {
	return "作品メモが変更されました。最新の内容を確認してください。"
}

var ErrMemoLimit = errors.New("作品メモの件数または本文が上限を超えています。")

func (s *Service) openCandidate(novelID, id, candidate string) (Session, Candidate, *os.File, error) {
	if !candidateID.MatchString(candidate) {
		return Session{}, Candidate{}, nil, os.ErrNotExist
	}
	doc, err := readSession(s.stateDir, novelID, id)
	if err != nil {
		return doc, Candidate{}, nil, err
	}
	if s.expired(doc) {
		return doc, Candidate{}, nil, s.removeExpired(doc)
	}
	index := slices.IndexFunc(doc.Candidates, func(item Candidate) bool { return item.ID == candidate && item.Status == ready })
	if index < 0 {
		return doc, Candidate{}, nil, os.ErrNotExist
	}
	item := doc.Candidates[index]
	if item.MIME != "image/png" && item.MIME != "image/jpeg" && item.MIME != "image/webp" {
		return doc, Candidate{}, nil, os.ErrNotExist
	}
	file, err := os.Open(candidatePath(s.stateDir, doc, item.ID))
	return doc, item, file, err
}

func (s *Service) OpenImage(novelID, id, candidate string) (*os.File, string, error) {
	var file *os.File
	var item Candidate
	err := novelstate.WithLock(novelID, func() error {
		var err error
		_, item, file, err = s.openCandidate(novelID, id, candidate)
		return err
	})
	return file, item.MIME, err
}

func (s *Service) Adopt(ctx context.Context, novelID, id, candidate string, input Adoption) (memos.Memo, error) {
	var memo memos.Memo
	err := novelstate.WithLock(novelID, func() error {
		toc, err := s.library.GetToc(ctx, novelID)
		if err != nil {
			return err
		}
		if toc == nil || toc.NovelID != novelID {
			return os.ErrNotExist
		}
		doc, item, file, err := s.openCandidate(novelID, id, candidate)
		if err != nil {
			return err
		}
		defer file.Close()
		db, err := memos.Open(s.stateDir, novelID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		items := slices.Clone(db.Memos())
		index := -1
		if input.MemoID != "" {
			index = memos.MemoIndex(items, input.MemoID)
			if index < 0 {
				return os.ErrNotExist
			}
			memo = items[index]
			if memo.Version != input.ExpectedVersion {
				return &MemoConflict{Current: memo}
			}
		} else {
			if db.MemoLimitReached() {
				return ErrMemoLimit
			}
			if doc.Boundary == "" || strings.Trim(doc.Boundary, "0123456789") != "" {
				return os.ErrNotExist
			}
			memo = memos.Memo{
				VisibleFromEpisodeIndex: doc.Boundary,
				ID:                      "memo_" + rand.Text(), Title: fmt.Sprintf("ワールドマップ（第%d話時点）", doc.BoundaryNumber), CreatedAt: now,
				Source: &memos.Source{Kind: "world_map", EpisodeIndex: &doc.Boundary, BoundaryEpisodeNumber: doc.BoundaryNumber},
			}
		}
		data, err := io.ReadAll(io.LimitReader(file, memos.MaxAssetBytes+1))
		if err != nil {
			return err
		}
		asset, err := db.PutAsset(data, now)
		if err != nil {
			return err
		}
		section := fmt.Sprintf("![ワールドマップ](memo-asset:%s)\n\n第%d話までの情報から AI で生成（%s、%s）",
			asset, doc.BoundaryNumber, markdownText(item.ModelID), item.CreatedAt.Format(time.DateOnly))
		if input.IncludePlaces && doc.Spec != nil {
			for _, region := range doc.Spec.Regions {
				section += "\n- " + markdownText(region.Name)
			}
			for _, place := range doc.Spec.Places {
				section += "\n- " + markdownText(place.Name)
			}
		}
		if strings.TrimSpace(memo.Body) != "" {
			memo.Body += "\n\n"
		}
		memo.Body += section
		if len(memo.Body) > memos.MaxBodyBytes {
			return ErrMemoLimit
		}
		memo.Version++
		memo.UpdatedAt = now
		if index < 0 {
			items = append(items, memo)
		} else {
			items[index] = memo
		}
		if err := db.Save(items); err != nil {
			return err
		}
		// Memo persistence is already complete, even if refreshing retention fails.
		doc.UpdatedAt = now
		_ = writeSession(s.stateDir, doc)
		return nil
	})
	return memo, err
}

var markdownEscapes = strings.NewReplacer(
	"\n", " ", "\r", " ", "\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]",
	"<", "\\<", ">", "\\>", "&", "\\&", "|", "\\|", "~", "\\~", "!", "\\!",
)

func markdownText(text string) string { return markdownEscapes.Replace(text) }
