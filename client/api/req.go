package api

import (
	"client/config"
	"client/dto"
	"net/http"
	"net/url"
)

type APIClient struct {
	Client *RestClient
}

func NewAPIClient(cfg config.Config) *APIClient {
	return &APIClient{
		Client: NewRestClient(RestClientConfig{
			BaseUrl: cfg.BaseUrl,
			Dump:    cfg.Dump,
			Timeout: cfg.Timeout,
		}),
	}
}

func (c *APIClient) SubmitOrder(body dto.Order) Query[dto.Order] {
	return NewQuery[dto.Order](c.Client).
		WithMethod(http.MethodPost).
		WithPath("/orders").
		WithBody(body)
}

func (c *APIClient) GetOrderByID(orderID string) Query[dto.Order] {
	return NewQuery[dto.Order](c.Client).
		WithMethod(http.MethodGet).
		WithPath("/orders/%s", url.PathEscape(orderID))
}

func (c *APIClient) GetOrdersByTable(tableNumber, status string) Query[[]dto.Order] {
	q := NewQuery[[]dto.Order](c.Client).
		WithMethod(http.MethodGet).
		WithPath("/tables/%s/orders", url.PathEscape(tableNumber))
	if status != "" {
		q = q.WithQueryParam("status", status)
	}
	return q
}

func (c *APIClient) PayOrder(orderID string, body dto.PayOrderReq) Query[dto.Order] {
	return NewQuery[dto.Order](c.Client).
		WithMethod(http.MethodPost).
		WithPath("/orders/%s/pay", url.PathEscape(orderID)).
		WithBody(body)
}
