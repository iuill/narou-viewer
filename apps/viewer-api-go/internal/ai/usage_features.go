package ai

const (
	FeatureReaderAssistant          = "reader_assistant"
	FeatureExtraction               = "extraction"
	FeatureReaderProofread          = "reader_proofread"
	FeatureWorldMapSpec             = "world_map_spec"
	FeatureWorldMapPrompt           = "world_map_prompt"
	FeatureWorldMapImage            = "world_map_image"
	FeatureEpisodeIllustrationPlan  = "episode_illustration_plan"
	FeatureEpisodeIllustrationImage = "episode_illustration_image"
	FeaturePublicationCover         = "publication_cover_image"
)

func normalizeUsageFeature(feature string) string {
	if feature == "reader-assistant" {
		return FeatureReaderAssistant
	}
	return feature
}
