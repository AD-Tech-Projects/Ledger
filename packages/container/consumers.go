package container

// Consumers groups the queue consumers. There is no consumer yet: it only exposes the shared services, which the
// consumers will use
type Consumers struct {
	Services *Services
}

func newConsumers(svc *Services) *Consumers {
	return &Consumers{Services: svc}
}
