package connector

import (
	"fmt"
	"sync"

	"dex-auth/internal/domain"
)

// Registry stores active connectors in deterministic display order
// and supports safe hot-reloading (Register, Upsert, Delete) at runtime.
type Registry struct {
	mu    sync.RWMutex
	order []string
	byID  map[string]domain.Connector
}

// NewRegistry creates an empty Connector Registry.
func NewRegistry() *Registry {
	return &Registry{
		byID: make(map[string]domain.Connector),
	}
}

// Register adds a new connector to the registry (fails if ID already exists).
func (r *Registry) Register(c domain.Connector) error {
	info := c.Info()
	if info.ID == "" {
		return fmt.Errorf("connector id must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[info.ID]; exists {
		return fmt.Errorf("duplicate connector id: %s", info.ID)
	}
	r.order = append(r.order, info.ID)
	r.byID[info.ID] = c
	return nil
}

// Upsert registers or replaces a connector at runtime.
func (r *Registry) Upsert(c domain.Connector) error {
	info := c.Info()
	if info.ID == "" {
		return fmt.Errorf("connector id must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[info.ID]; !exists {
		r.order = append(r.order, info.ID)
	}
	r.byID[info.ID] = c
	return nil
}

// Delete removes a connector from the live registry.
func (r *Registry) Delete(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[id]; !exists {
		return false
	}
	delete(r.byID, id)
	filtered := r.order[:0]
	for _, existing := range r.order {
		if existing != id {
			filtered = append(filtered, existing)
		}
	}
	r.order = filtered
	return true
}

// Get retrieves a connector by ID.
func (r *Registry) Get(id string) (domain.Connector, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.byID[id]
	return c, ok
}

// List returns metadata for all registered connectors in registration order.
func (r *Registry) List() []domain.ConnectorInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.ConnectorInfo, 0, len(r.order))
	for _, id := range r.order {
		if c, ok := r.byID[id]; ok {
			out = append(out, c.Info())
		}
	}
	return out
}
