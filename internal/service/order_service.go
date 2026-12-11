package service

import (
	"context"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}

	var totalPrice int64 = 0

	for _, item := range input.Items {

		if strings.TrimSpace(item.Name) == "" || item.Price <= 0 || item.Quantity <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}

		totalPrice += item.Price * int64(item.Quantity)
	}

	createdAt := time.Now()
	history := []order.StatusChange{
		{
			Status:    order.StatusNew,
			ChangedAt: createdAt,
		},
	}

	newOrder := order.Order{
		Items:      input.Items,
		TotalPrice: totalPrice,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History:    history,
	}
	return s.repository.Create(ctx, newOrder)
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	foundOrder, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}

	switch foundOrder.Status {
	case order.StatusNew:
		if status != order.StatusProcessing && status != order.StatusCancelled {
			return order.Order{}, order.ErrInvalidStatusTransition
		}
	case order.StatusProcessing:
		if status != order.StatusCompleted && status != order.StatusCancelled {
			return order.Order{}, order.ErrInvalidStatusTransition
		}
	default:
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	foundOrder.Status = status
	statusChange := order.StatusChange{
		Status:    status,
		ChangedAt: time.Now(),
	}
	foundOrder.History = append(foundOrder.History, statusChange)

	return s.repository.Update(ctx, foundOrder)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	foundOrder, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return []order.StatusChange{}, err
	}

	return foundOrder.History, nil
}
