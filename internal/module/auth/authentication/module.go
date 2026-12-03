package authentication

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(users userService, hasher passwordHasher, sessions sessionService) *Module {
	service := NewService(users, hasher, sessions)
	return &Module{
		Handler: NewHandler(service),
		Service: service,
	}
}
