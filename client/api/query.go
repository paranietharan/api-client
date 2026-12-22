package api

import (
	"bytes"
	errors "client/error"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type Resp interface {
	any
}

type Query[R Resp] struct {
	cli         Client
	Method      string
	Path        string
	QueryParams url.Values
	Body        []byte
	marshalErr  error
}

func NewQuery[R Resp](c Client) Query[R] {
	return Query[R]{
		cli:    c,
		Method: http.MethodGet,
	}
}

func (p Query[R]) WithMethod(method string) Query[R] {
	p.Method = method
	return p
}

func (p Query[R]) WithPath(format string, v ...any) Query[R] {
	p.Path = fmt.Sprintf(format, v...)
	return p
}

func (p Query[R]) WithQueryParam(key, value string) Query[R] {
	cloned := make(url.Values, len(p.QueryParams)+1)
	for k, vals := range p.QueryParams {
		cp := make([]string, len(vals))
		copy(cp, vals)
		cloned[k] = cp
	}
	cloned.Set(key, value)
	p.QueryParams = cloned
	return p
}

func (p Query[R]) WithBody(body any) Query[R] {
	b, err := json.Marshal(body)
	if err != nil {
		p.marshalErr = fmt.Errorf("failed to marshal request body: %w", err)
		return p
	}
	p.Body = b
	p.marshalErr = nil
	return p
}

func (p Query[R]) Do(ctx context.Context) (R, error) {
	span := trace.SpanFromContext(ctx)
	span.AddEvent("DoAPIQuery")
	span.SetAttributes(attribute.String("method", p.Method), attribute.String("path", p.Path))

	var rsp R
	if p.marshalErr != nil {
		return rsp, p.marshalErr
	}

	urlPath, err := url.JoinPath(p.cli.getBaseURL(), p.Path)
	if err != nil {
		return rsp, err
	}
	if len(p.QueryParams) > 0 {
		u, err := url.Parse(urlPath)
		if err != nil {
			return rsp, err
		}
		u.RawQuery = p.QueryParams.Encode()
		urlPath = u.String()
	}

	var bodyReader io.Reader
	if len(p.Body) > 0 {
		bodyReader = bytes.NewReader(p.Body)
	}

	httpRsp, err := p.cli.do(ctx, p.Method, urlPath, bodyReader)
	if err != nil {
		return rsp, err
	}
	defer func() { _ = httpRsp.Body.Close() }()

	rawBody, err := io.ReadAll(httpRsp.Body)
	if err != nil {
		return rsp, fmt.Errorf("failed to read response body: %w", err)
	}
	msg := extractErrorMessage(rawBody)

	switch httpRsp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		if err := json.Unmarshal(rawBody, &rsp); err != nil {
			return rsp, fmt.Errorf("failed to decode response: %w (body: %s)", err, string(rawBody))
		}
		return rsp, nil
	case http.StatusBadRequest:
		return rsp, fmt.Errorf("%w: %s", errors.ErrBadRequest, msg)
	case http.StatusUnauthorized, http.StatusForbidden:
		return rsp, fmt.Errorf("%w: %s", errors.ErrInvalidAuth, msg)
	case http.StatusNotFound:
		return rsp, fmt.Errorf("%w: %s", errors.ErrNotFound, msg)
	case http.StatusConflict:
		return rsp, fmt.Errorf("%w: %s", errors.ErrConflict, msg)
	case http.StatusTooManyRequests:
		return rsp, fmt.Errorf("%w: %s", errors.ErrTooManyRequests, msg)
	default:
		return rsp, fmt.Errorf("%w (status %d): %s", errors.ErrInternalAPICall, httpRsp.StatusCode, msg)
	}
}

func extractErrorMessage(raw []byte) string {
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && strings.TrimSpace(payload.Error) != "" {
		return strings.TrimSpace(payload.Error)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "empty error response"
	}
	return trimmed
}
