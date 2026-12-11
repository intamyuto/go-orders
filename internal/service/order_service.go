package service

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
	statusMu   sync.Mutex
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	var total int64
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || item.Quantity <= 0 || item.Price <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}
		// Check the remaining capacity before multiplying price by quantity.
		if item.Price > (math.MaxInt64-total)/int64(item.Quantity) {
			return order.Order{}, order.ErrInvalidOrder
		}
		total += item.Price * int64(item.Quantity)
	}
	now := time.Now().UTC()
	return s.repository.Create(ctx, order.Order{
		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	})
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}
	// Serialize the read, transition check and write for this in-memory service.
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	o, err := s.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	allowed := o.Status == order.StatusNew && (status == order.StatusProcessing || status == order.StatusCancelled) ||
		o.Status == order.StatusProcessing && (status == order.StatusCompleted || status == order.StatusCancelled)
	if !allowed {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	o.Status = status
	o.History = append(o.History, order.StatusChange{Status: status, ChangedAt: time.Now().UTC()})
	return s.repository.Update(ctx, o)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	o, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return o.History, nil
}
