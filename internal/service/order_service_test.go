package service_test

import (
	"context"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

type fakeRepository struct {
	orders []order.Order
}

func (r *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.orders = append(r.orders, value)
	return value, nil
}

func (r *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	for _, value := range r.orders {
		if value.ID == id {
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (r *fakeRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	for i := range r.orders {
		if r.orders[i].ID == value.ID {
			r.orders[i] = value

			return value, nil
		}
	}

	return order.Order{}, order.ErrOrderNotFound
}

func (r *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	return r.orders, nil
}

func TestCreate_Success(t *testing.T) {
	repo := &fakeRepository{
		orders: []order.Order{
			{ID: 1},
			{ID: 2},
		},
	}
	svc := service.NewOrderService(repo)
	input := order.CreateOrderInput{
		Items: []order.Item{
			{Name: "Keyboard", Quantity: 2, Price: 5000},
			{Name: "Mouse", Quantity: 3, Price: 1200},
		},
	}
	got, err := svc.Create(context.Background(), input)

	require.NoError(t, err)
	require.Equal(t, int64(13600), got.TotalPrice)
}

func TestCreate_InvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		input order.CreateOrderInput
	}{
		{
			name:  "нет товаров",
			input: order.CreateOrderInput{},
		},
		{
			name: "пустое название",
			input: order.CreateOrderInput{
				Items: []order.Item{
					{Name: "", Quantity: 1, Price: 1},
				},
			},
		},
		{
			name: "нулевая цена",
			input: order.CreateOrderInput{
				Items: []order.Item{
					{Name: "Keyboard", Quantity: 1, Price: 0},
				},
			},
		},
		{
			name: "нулевое количество",
			input: order.CreateOrderInput{
				Items: []order.Item{
					{Name: "Keyboard", Quantity: 0, Price: 1},
				},
			},
		},
		{
			name:  "отрицательная цена",
			input: order.CreateOrderInput{Items: []order.Item{{Name: "Keyboard", Quantity: 1, Price: -1}}},
		},
		{
			name:  "отрицательное количество",
			input: order.CreateOrderInput{Items: []order.Item{{Name: "Keyboard", Quantity: -1, Price: 1}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}
			svc := service.NewOrderService(repo)

			_, err := svc.Create(context.Background(), tt.input)

			require.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}
}

func TestGetByID(t *testing.T) {
	tests := []struct {
		name      string
		orders    []order.Order
		id        int64
		wantOrder order.Order
		wantErr   error
	}{
		{
			name: "заказ найден",
			orders: []order.Order{
				{ID: 1, Status: order.StatusNew},
				{ID: 2, Status: order.StatusProcessing},
			},
			id:        2,
			wantOrder: order.Order{ID: 2, Status: order.StatusProcessing},
			wantErr:   nil,
		},
		{
			name: "заказ не найден",
			orders: []order.Order{
				{ID: 1, Status: order.StatusNew},
			},
			id:        2,
			wantOrder: order.Order{},
			wantErr:   order.ErrOrderNotFound,
		},
		{
			name:      "список заказов пуст",
			orders:    []order.Order{},
			id:        1,
			wantOrder: order.Order{},
			wantErr:   order.ErrOrderNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{orders: tt.orders}
			svc := service.NewOrderService(repo)

			got, err := svc.GetByID(context.Background(), tt.id)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, tt.wantOrder, got)
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name       string
		orders     []order.Order
		wantOrders []order.Order
	}{
		{
			name: "список с заказами",
			orders: []order.Order{
				{ID: 1, Status: order.StatusNew},
				{ID: 2, Status: order.StatusProcessing},
			},
			wantOrders: []order.Order{
				{ID: 1, Status: order.StatusNew},
				{ID: 2, Status: order.StatusProcessing},
			},
		},
		{
			name:       "пустой список заказов",
			orders:     []order.Order{},
			wantOrders: []order.Order{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{orders: tt.orders}
			svc := service.NewOrderService(repo)

			got, err := svc.List(context.Background())

			require.NoError(t, err)

			require.Equal(t, tt.wantOrders, got)
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	tests := []struct {
		name    string
		from    order.Status
		to      order.Status
		id      int64
		wantErr error
	}{
		{name: "новый заказ в обработку", from: order.StatusNew, to: order.StatusProcessing, id: 1},
		{name: "новый заказ отменён", from: order.StatusNew, to: order.StatusCancelled, id: 1},
		{name: "заказ в обработке завершён", from: order.StatusProcessing, to: order.StatusCompleted, id: 1},
		{name: "заказ в обработке отменён", from: order.StatusProcessing, to: order.StatusCancelled, id: 1},
		{name: "неизвестный статус", from: order.StatusNew, to: order.Status("unknown"), id: 1, wantErr: order.ErrInvalidStatus},
		{name: "нельзя сразу завершить новый заказ", from: order.StatusNew, to: order.StatusCompleted, id: 1, wantErr: order.ErrInvalidStatusTransition},
		{name: "нельзя повторить статус", from: order.StatusProcessing, to: order.StatusProcessing, id: 1, wantErr: order.ErrInvalidStatusTransition},
		{name: "завершённый заказ нельзя изменить", from: order.StatusCompleted, to: order.StatusCancelled, id: 1, wantErr: order.ErrInvalidStatusTransition},
		{name: "отменённый заказ нельзя изменить", from: order.StatusCancelled, to: order.StatusProcessing, id: 1, wantErr: order.ErrInvalidStatusTransition},
		{name: "заказ не найден", from: order.StatusNew, to: order.StatusProcessing, id: 2, wantErr: order.ErrOrderNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous := order.StatusChange{Status: tt.from, ChangedAt: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
			original := order.Order{ID: 1, Status: tt.from, History: []order.StatusChange{previous}}
			repo := &fakeRepository{orders: []order.Order{original}}
			svc := service.NewOrderService(repo)

			before := time.Now()
			got, err := svc.UpdateStatus(context.Background(), tt.id, tt.to)
			after := time.Now()

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, original, repo.orders[0])
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.to, got.Status)
			require.Equal(t, original.ID, got.ID)
			require.Len(t, got.History, 2)
			require.Equal(t, previous, got.History[0])
			require.Equal(t, tt.to, got.History[1].Status)
			require.False(t, got.History[1].ChangedAt.Before(before))
			require.False(t, got.History[1].ChangedAt.After(after))
			require.Equal(t, got, repo.orders[0])
		})
	}
}

func TestHistory(t *testing.T) {
	history := []order.StatusChange{
		{Status: order.StatusNew, ChangedAt: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Status: order.StatusProcessing, ChangedAt: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)},
	}
	tests := []struct {
		name    string
		orders  []order.Order
		id      int64
		want    []order.StatusChange
		wantErr error
	}{
		{name: "история заказа", orders: []order.Order{{ID: 1, History: history}}, id: 1, want: history},
		{name: "пустая история", orders: []order.Order{{ID: 1, History: []order.StatusChange{}}}, id: 1, want: []order.StatusChange{}},
		{name: "заказ не найден", id: 1, wantErr: order.ErrOrderNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{orders: tt.orders}
			svc := service.NewOrderService(repo)

			got, err := svc.History(context.Background(), tt.id)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestHistory_SequentialStatusChanges(t *testing.T) {
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &fakeRepository{orders: []order.Order{{
		ID: 1, Status: order.StatusNew,
		History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: createdAt}},
	}}}
	svc := service.NewOrderService(repo)
	ctx := context.Background()

	_, err := svc.UpdateStatus(ctx, 1, order.StatusProcessing)
	require.NoError(t, err)
	_, err = svc.UpdateStatus(ctx, 1, order.StatusCompleted)
	require.NoError(t, err)

	history, err := svc.History(ctx, 1)
	require.NoError(t, err)
	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)
	require.Equal(t, createdAt, history[0].ChangedAt)
	require.False(t, history[1].ChangedAt.Before(history[0].ChangedAt))
	require.False(t, history[2].ChangedAt.Before(history[1].ChangedAt))
}
