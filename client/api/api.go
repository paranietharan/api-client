package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"time"
)

type Client interface {
	getBaseURL() string
	do(ctx context.Context, method, url string, body io.Reader) (*http.Response, error)
}

type RestClientConfig struct {
	BaseUrl string
	Dump    bool
	Timeout time.Duration
}

type RestClient struct {
	RestClientConfig
	httpC http.Client
}

func NewRestClient(config RestClientConfig) *RestClient {
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	config.Timeout = timeout

	return &RestClient{
		RestClientConfig: config,
		httpC: http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *RestClient) newAuthorizedRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func (c *RestClient) do(ctx context.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := c.newAuthorizedRequest(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	if c.RestClientConfig.Dump {
		if bbReqDump, dumpErr := httputil.DumpRequestOut(req, true); dumpErr == nil {
			fmt.Printf("--- HTTP Request ---\n%s\n", string(bbReqDump))
		}
	}

	rsp, err := c.httpC.Do(req)
	if err != nil {
		return nil, err
	}

	if c.RestClientConfig.Dump {
		if bbRspDump, dumpErr := httputil.DumpResponse(rsp, true); dumpErr == nil {
			fmt.Printf("--- HTTP Response ---\n%s\n", string(bbRspDump))
		}
	}

	return rsp, nil
}

func (c *RestClient) getBaseURL() string {
	return c.RestClientConfig.BaseUrl
}
