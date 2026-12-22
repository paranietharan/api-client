package dto

import "time"

const (
	OrderStatusOpen   = "OPEN"
	OrderStatusClosed = "CLOSED"
)

type Order struct {
	ID            string     `json:"id,omitempty"`
	TableNumber   string     `json:"table_number"`
	Items         []Item     `json:"items"`
	TotalAmount   float64    `json:"total_amount,omitempty"`
	PaidAmount    float64    `json:"paid_amount,omitempty"`
	PaymentMethod string     `json:"payment_method,omitempty"`
	Status        string     `json:"status,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
}

type Item struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Qty       int     `json:"qty"`
	UnitPrice float64 `json:"unit_price"`
	LineTotal float64 `json:"line_total,omitempty"`
}

type OrderReq struct {
	ID          string    `json:"id"`
	TableNumber string    `json:"table_number" binding:"required"`
	Items       []ReqItem `json:"items" binding:"required,min=1,dive"`
}

type ReqItem struct {
	Name string `json:"name" binding:"required"`
	Qty  int    `json:"qty" binding:"required,gt=0"`
}

type PayOrderReq struct {
	Amount        float64 `json:"amount" binding:"required,gt=0"`
	PaymentMethod string  `json:"payment_method"`
}

type DemoFlowReq struct {
	TableNumber   string    `json:"table_number" binding:"required"`
	Items         []ReqItem `json:"items" binding:"required,min=1,dive"`
	PaymentMethod string    `json:"payment_method"`
}

type OrderFlowResult struct {
	PlacedOrder       Order   `json:"placed_order"`
	TableOrdersBefore []Order `json:"table_orders_before"`
	PaidOrder         Order   `json:"paid_order"`
	RefetchedOrder    Order   `json:"refetched_order"`
	TableOrdersAfter  []Order `json:"table_orders_after"`
	ConfirmedClosed   bool    `json:"confirmed_closed"`
}
