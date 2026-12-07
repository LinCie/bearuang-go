package authentication

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(hasher passwordHasher, users userService, sessions sessionService) *Module {
	service := NewService(hasher, users, sessions)
	handler := NewHandler(service)
	return &Module{
		Handler: handler,
		Service: service,
	}
}
