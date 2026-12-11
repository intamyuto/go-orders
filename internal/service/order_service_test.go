package service_test

import (
	"context"
	"math"

	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct{ saved order.Order }

func (f *fakeRepo) Create(_ context.Context, o order.Order) (order.Order, error) {
	o.ID = 1
	f.saved = o
	return o, nil
}
func (f *fakeRepo) GetByID(_ context.Context, id int64) (order.Order, error) {
	if id != f.saved.ID {
		return order.Order{}, order.ErrOrderNotFound
	}
	return f.saved, nil
}
func (f *fakeRepo) List(context.Context) ([]order.Order, error) {
	if f.saved.ID == 0 {
		return []order.Order{}, nil
	}
	return []order.Order{f.saved}, nil
}
func (f *fakeRepo) Update(_ context.Context, o order.Order) (order.Order, error) {
	f.saved = o
	return o, nil
}

func TestCreateInvalid(t *testing.T) {
	for name, items := range map[string][]order.Item{
		"empty":             nil,
		"name":              {{Quantity: 1, Price: 1}},
		"spaces":            {{Name: "  ", Quantity: 1, Price: 1}},
		"zero quantity":     {{Name: "A", Price: 1}},
		"negative quantity": {{Name: "A", Quantity: -1, Price: 1}},
		"zero price":        {{Name: "A", Quantity: 1}},
		"negative price":    {{Name: "A", Quantity: 1, Price: -1}},
		"product overflow":  {{Name: "A", Quantity: 2, Price: math.MaxInt64}},
		"sum overflow":      {{Name: "A", Quantity: 1, Price: math.MaxInt64}, {Name: "B", Quantity: 1, Price: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &fakeRepo{}
			_, err := service.NewOrderService(repo).Create(context.Background(), order.CreateOrderInput{Items: items})
			require.ErrorIs(t, err, order.ErrInvalidOrder)
			require.Zero(t, repo.saved)
		})
	}
}

func TestOrderService(t *testing.T) {
	ctx := context.Background()
	s := service.NewOrderService(&fakeRepo{})
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.Empty(t, list)
	items := []order.Item{{Name: "A", Quantity: 2, Price: 75}, {Name: "B", Quantity: 3, Price: 10}}
	o, err := s.Create(ctx, order.CreateOrderInput{Items: items})
	require.NoError(t, err)
	require.Positive(t, o.ID)
	require.Equal(t, items, o.Items)
	require.Equal(t, int64(180), o.TotalPrice)
	require.Equal(t, order.StatusNew, o.Status)
	require.NotZero(t, o.CreatedAt)
	require.Equal(t, []order.StatusChange{{Status: order.StatusNew, ChangedAt: o.CreatedAt}}, o.History)
	got, err := s.GetByID(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, o, got)
	list, err = s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{o}, list)
	_, err = s.GetByID(ctx, 2)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.History(ctx, 2)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.UpdateStatus(ctx, 2, order.StatusProcessing)
	require.ErrorIs(t, err, order.ErrOrderNotFound)

	for _, status := range []order.Status{order.StatusProcessing, order.StatusCompleted} {
		updated, err := s.UpdateStatus(ctx, o.ID, status)
		require.NoError(t, err)
		require.Equal(t, status, updated.Status)
	}
	history, err := s.History(ctx, o.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	for i, status := range []order.Status{order.StatusNew, order.StatusProcessing, order.StatusCompleted} {
		require.Equal(t, status, history[i].Status)
		if i > 0 {
			require.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
		}
	}
}

func TestTransitions(t *testing.T) {
	ctx := context.Background()
	allowed := map[order.Status][]order.Status{
		"new":        {"processing", "cancelled"},
		"processing": {"completed", "cancelled"},
		"completed":  nil,
		"cancelled":  nil,
	}
	for from, targets := range allowed {
		for _, to := range []order.Status{"new", "processing", "completed", "cancelled", "unknown"} {
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				initial := order.Order{ID: 1, Status: from, History: []order.StatusChange{{Status: from}}}
				repo := &fakeRepo{saved: initial}
				_, err := service.NewOrderService(repo).UpdateStatus(ctx, 1, to)
				allowedTransition := false
				for _, target := range targets {
					if target == to {
						allowedTransition = true
						break
					}
				}
				switch {
				case to == "unknown":
					require.ErrorIs(t, err, order.ErrInvalidStatus)
				case allowedTransition:
					require.NoError(t, err)
					require.Equal(t, to, repo.saved.Status)
					require.Len(t, repo.saved.History, 2)
					require.Equal(t, to, repo.saved.History[1].Status)
					return
				default:
					require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
				}
				require.Equal(t, initial, repo.saved)
			})
		}
	}
}
