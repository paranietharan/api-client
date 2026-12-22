package store

import (
	"demo-api/model"
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrOrderNotFound      = errors.New("order not found")
	ErrOrderAlreadyExists = errors.New("order already exists")
)

type MemoryOrderStore struct {
	mu       sync.RWMutex
	orders   map[string]model.Order
	orderIDs []string
	seq      uint64
}

func NewMemoryOrderStore() *MemoryOrderStore {
	return &MemoryOrderStore{
		orders:   make(map[string]model.Order),
		orderIDs: make([]string, 0),
	}
}

func cloneOrder(o model.Order) model.Order {
	cp := o
	if o.Items != nil {
		cp.Items = make([]model.OrderItem, len(o.Items))
		copy(cp.Items, o.Items)
	}
	if o.ClosedAt != nil {
		t := *o.ClosedAt
		cp.ClosedAt = &t
	}
	return cp
}

func (s *MemoryOrderStore) NextID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return fmt.Sprintf("ORD-%04d", s.seq)
}

func (s *MemoryOrderStore) Create(order model.Order) (model.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.orders[order.ID]; exists {
		return model.Order{}, ErrOrderAlreadyExists
	}

	cloned := cloneOrder(order)
	s.orders[order.ID] = cloned
	s.orderIDs = append(s.orderIDs, order.ID)
	return cloneOrder(cloned), nil
}

func (s *MemoryOrderStore) GetByID(id string) (model.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.orders[id]
	if !ok {
		return model.Order{}, ErrOrderNotFound
	}
	return cloneOrder(o), nil
}

func (s *MemoryOrderStore) ListByTable(tableNumber, status string) []model.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]model.Order, 0)
	for _, id := range s.orderIDs {
		o := s.orders[id]
		if !strings.EqualFold(o.TableNumber, tableNumber) {
			continue
		}
		if status != "" && !strings.EqualFold(o.Status, status) {
			continue
		}
		result = append(result, cloneOrder(o))
	}
	return result
}

func (s *MemoryOrderStore) ListAll(status string) []model.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]model.Order, 0)
	for _, id := range s.orderIDs {
		o := s.orders[id]
		if status != "" && !strings.EqualFold(o.Status, status) {
			continue
		}
		result = append(result, cloneOrder(o))
	}
	return result
}

func (s *MemoryOrderStore) UpdateByID(id string, fn func(*model.Order) error) (model.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	o, ok := s.orders[id]
	if !ok {
		return model.Order{}, ErrOrderNotFound
	}

	working := cloneOrder(o)
	if err := fn(&working); err != nil {
		return model.Order{}, err
	}

	s.orders[id] = cloneOrder(working)
	return cloneOrder(working), nil
}
