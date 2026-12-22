package model

import "time"

const (
	StatusOpen   = "OPEN"
	StatusClosed = "CLOSED"
)

type OrderItem struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Qty       int     `json:"qty"`
	UnitPrice float64 `json:"unit_price"`
	LineTotal float64 `json:"line_total"`
}

type Order struct {
	ID            string      `json:"id"`
	TableNumber   string      `json:"table_number"`
	Items         []OrderItem `json:"items"`
	TotalAmount   float64     `json:"total_amount"`
	PaidAmount    float64     `json:"paid_amount"`
	PaymentMethod string      `json:"payment_method,omitempty"`
	Status        string      `json:"status"`
	CreatedAt     time.Time   `json:"created_at"`
	ClosedAt      *time.Time  `json:"closed_at,omitempty"`
}

type CreateOrderRequest struct {
	ID          string      `json:"id"`
	TableNumber string      `json:"table_number"`
	Items       []OrderItem `json:"items"`
}

type PayOrderRequest struct {
	Amount        float64 `json:"amount"`
	PaymentMethod string  `json:"payment_method"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
