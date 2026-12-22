package storageusage

import (
	"context"
)

func (s *Service) Collect(ctx context.Context) (StorageUsage, error) {
	return s.CollectWithProgress(ctx, nil)
}
