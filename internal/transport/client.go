package transport

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"

	"nexus-proxy-for-trae/internal/plugin"
)

// Client is the HTTP client for communicating with the Nexus backend.
type Client struct {
	httpClient    *http.Client
	streamClient  *http.Client
}

// NewClient creates a new transport client.
func NewClient(timeout time.Duration, tlsSkipVerify bool) *Client {
	// Clone from DefaultTransport to preserve HTTP/2 support
	base, _ := http.DefaultTransport.(*http.Transport)
	transport := base.Clone()
	if tlsSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	streamTransport := transport.Clone()

	return &Client{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
		streamClient: &http.Client{
			// No timeout for streaming — managed by the caller via context
			Transport: streamTransport,
		},
	}
}

// Do sends a non-streaming request and returns the full response body.
func (c *Client) Do(req *plugin.ConvertedRequest) (int, http.Header, []byte, error) {
	httpReq, err := http.NewRequest(req.Method, req.URL, bytes.NewReader(req.Body))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("create request: %w", err)
	}
	for k, v := range req.Headers {
		httpReq.Header[k] = v
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("read response body: %w", err)
	}

	return resp.StatusCode, resp.Header, body, nil
}

// DoStream sends a streaming request and returns the response for streaming reads.
func (c *Client) DoStream(req *plugin.ConvertedRequest) (int, http.Header, io.ReadCloser, error) {
	httpReq, err := http.NewRequest(req.Method, req.URL, bytes.NewReader(req.Body))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("create request: %w", err)
	}
	for k, v := range req.Headers {
		httpReq.Header[k] = v
	}

	resp, err := c.streamClient.Do(httpReq)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("do stream request: %w", err)
	}

	return resp.StatusCode, resp.Header, resp.Body, nil
}
