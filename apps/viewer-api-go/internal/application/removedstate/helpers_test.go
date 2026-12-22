package removedstate

import (
	"narou-viewer/apps/viewer-api-go/internal/application/readertextcache"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func NewService(stateStore *store.Store, stateDir string, aiUsageDBPath string) *Service {
	return NewServiceWithReaderSearchCache(stateStore, stateDir, aiUsageDBPath, readertextcache.New(stateDir))
}
