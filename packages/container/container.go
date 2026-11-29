// Package container is the composition root of the application: it builds the repositories and the services once, from
// the database connection, and hands them to the entry points (the HTTP API and the future queue consumers), so all of
// them share the same instances
package container

import (
	"sync"

	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/handlers"
)

// Container holds the shared repositories and services. Build it once at startup with New
type Container struct {
	api       func() *handlers.Handlers
	consumers func() *Consumers
}

// New builds the repositories and the services over the database connection. The entry points are built lazily, once,
// by API and Consumers
func New(db *gorm.DB) *Container {
	services := newServices(newRepositories(db))

	return &Container{
		api:       sync.OnceValue(func() *handlers.Handlers { return newHandlers(services) }),
		consumers: sync.OnceValue(func() *Consumers { return newConsumers(services) }),
	}
}

// API returns the handlers of the HTTP API; every call returns the same instance
func (c *Container) API() *handlers.Handlers {
	return c.api()
}

// Consumers returns the queue consumers; every call returns the same instance
func (c *Container) Consumers() *Consumers {
	return c.consumers()
}
