package ai

func openRouterChatCompletionsURL() string {
	endpoint, err := openRouterChatCompletionsEndpoint()
	if err != nil {
		return ""
	}
	return endpoint
}
