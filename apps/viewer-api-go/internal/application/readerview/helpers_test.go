package readerview

func NewService(library LibraryPort, state StatePort) *Service {
	return NewServiceWithTextCache(library, state, nil)
}
