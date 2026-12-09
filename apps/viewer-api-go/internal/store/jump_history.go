package store

import "narou-viewer/apps/viewer-api-go/internal/state/jumphistory"

func (s *Store) ListReaderJumpHistory(novelID string) ([]jumphistory.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.jumpHistory.List(novelID)
}

func (s *Store) AppendReaderJumpHistory(novelID string, location jumphistory.Location) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if deleted, err := s.isNovelDeletedLocked(novelID); err != nil {
		return err
	} else if deleted {
		return ErrNovelStateDeleted
	}
	return s.jumpHistory.Append(novelID, location)
}
