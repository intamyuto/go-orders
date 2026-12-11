package order

import "time"

type Status string

const (
	StatusNew        Status = "new"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

type Item struct {
	// Name must contain at least one non-whitespace character.
	Name     string `json:"name" validate:"required,min=1"`
	Quantity int    `json:"quantity" validate:"required,min=1"`
	Price    int64  `json:"price" validate:"required,min=1" format:"int64"`
}

type StatusChange struct {
	Status    Status    `json:"status" validate:"required"`
	ChangedAt time.Time `json:"changed_at" validate:"required" format:"date-time"`
}

type Order struct {
	ID         int64          `json:"id" validate:"required,min=1" format:"int64"`
	Items      []Item         `json:"items" validate:"required,min=1"`
	TotalPrice int64          `json:"total_price" validate:"required,min=1" format:"int64"`
	Status     Status         `json:"status" validate:"required"`
	CreatedAt  time.Time      `json:"created_at" validate:"required" format:"date-time"`
	History    []StatusChange `json:"-"`
}

type CreateOrderInput struct {
	Items []Item `json:"items" validate:"required,min=1"`
}

type UpdateStatusInput struct {
	Status Status `json:"status" validate:"required"`
}
