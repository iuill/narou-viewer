package httpapi

import (
	"context"

	"narou-viewer/apps/viewer-api-go/internal/application/extractionruntime"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"

	_ "modernc.org/sqlite"
)

func setCharacterJobProgress(job *extractdomain.Job, progress int, stage string, currentBatchIndex *int, batchCount *int, generatedCharacterCount *int) {
	extractionruntime.SetExtractionJobProgress(job, progress, stage, currentBatchIndex, batchCount, generatedCharacterCount, nil)
}
func characterJobBatchProgressPercent(completedBatches int, batchCount int) int {
	return extractionruntime.ExtractionJobBatchProgressPercent(completedBatches, batchCount)
}
func valueOrDefaultInt(value *int, fallback int) int {
	return extractionruntime.ValueOrDefaultInt(value, fallback)
}
func valueOrDefaultString(value *string, fallback string) string {
	return extractionruntime.ValueOrDefaultString(value, fallback)
}
func (s *Server) processCharacterJob(ctx context.Context, novelID string, job extractdomain.Job) bool {
	processor := extractionruntime.NewProcessor(extractionruntime.Dependencies{
		StateDir: s.stateDir(),
		Workflow: s.extractionRuntime().Workflow(),
		Logger:   logExtractionTiming,
	})
	return processor.Process(ctx, novelID, job)
}
