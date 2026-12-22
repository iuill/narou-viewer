package ai

func openRouterChatCompletionsURL() string {
	endpoint, err := openRouterChatCompletionsEndpoint()
	if err != nil {
		return ""
	}
	return endpoint
}

func DefaultSettings(preferredMode string) SettingsResponse {
	profileID := "default"
	modelID := "openrouter/auto"
	return SettingsResponse{
		APIBaseURLConfigured:       false,
		MasterPassphraseConfigured: false,
		PreferredMode:              preferredMode,
		EffectiveGenerationMode:    effectiveMode(preferredMode),
		Settings: SettingsMetadata{
			SelectedProfileID: &profileID,
			SharedProviders: SharedProviders{
				OpenRouter: ProviderMetadata{
					HasAPIKey:    false,
					APIKeyMasked: nil,
					UpdatedAt:    nil,
				},
				GoogleBooks: ProviderMetadata{
					HasAPIKey:    false,
					APIKeyMasked: nil,
					UpdatedAt:    nil,
				},
			},
			Profiles: []Profile{
				{
					ID:       profileID,
					Label:    "Default",
					Provider: "openrouter",
					Credentials: ProfileCredentials{
						Source:       "shared",
						HasAPIKey:    false,
						APIKeyMasked: nil,
						UpdatedAt:    nil,
					},
					ModelID:           &modelID,
					ProviderOrder:     []string{},
					AllowFallbacks:    false,
					RequireParameters: true,
					UpdatedAt:         nil,
				},
			},
			ExtractionStrategyModels: ExtractionStrategyModels{},
		},
	}
}

func effectiveMode(preferredMode string) string {
	if preferredMode == "heuristic" {
		return "heuristic"
	}
	return "disabled"
}
