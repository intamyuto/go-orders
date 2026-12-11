package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	items  []order.Order
	nextID int64
	mu     sync.RWMutex
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func clone(o order.Order) order.Order {
	o.Items = slices.Clone(o.Items)
	o.History = slices.Clone(o.History)
	return o
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	value.ID = r.nextID
	r.nextID++
	r.items = append(r.items, clone(value))
	return value, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	// IDs are contiguous because orders cannot be deleted.
	if id < 1 || id > int64(len(r.items)) {
		return order.Order{}, order.ErrOrderNotFound
	}
	return clone(r.items[id-1]), nil
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]order.Order, len(r.items))
	for i, o := range r.items {
		out[i] = clone(o)
	}
	return out, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if value.ID < 1 || value.ID > int64(len(r.items)) {
		return order.Order{}, order.ErrOrderNotFound
	}
	r.items[value.ID-1] = clone(value)
	return value, nil
}
