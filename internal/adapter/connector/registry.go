package connector

import (
	"fmt"

	"dex-auth/internal/domain"
)

// Registry stores active connectors in deterministic display order.
type Registry struct {
	order []string
	byID  map[string]domain.Connector
}

// NewRegistry creates an empty Connector Registry.
func NewRegistry() *Registry {
	return &Registry{
		byID: make(map[string]domain.Connector),
	}
}

// Register adds a connector to the registry.
func (r *Registry) Register(c domain.Connector) error {
	info := c.Info()
	if info.ID == "" {
		return fmt.Errorf("connector id must not be empty")
	}
	if _, exists := r.byID[info.ID]; exists {
		return fmt.Errorf("duplicate connector id: %s", info.ID)
	}
	r.order = append(r.order, info.ID)
	r.byID[info.ID] = c
	return nil
}

// Get retrieves a connector by ID.
func (r *Registry) Get(id string) (domain.Connector, bool) {
	c, ok := r.byID[id]
	return c, ok
}

// List returns metadata for all registered connectors in registration order.
func (r *Registry) List() []domain.ConnectorInfo {
	out := make([]domain.ConnectorInfo, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.byID[id].Info())
	}
	return out
}
