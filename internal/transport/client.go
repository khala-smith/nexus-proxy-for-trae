package transport

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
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
// Retries on EOF errors caused by stale HTTP/2 connections.
func (c *Client) DoStream(req *plugin.ConvertedRequest) (int, http.Header, io.ReadCloser, error) {
	const maxRetries = 3

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 1s, 2s, 4s
			delay := time.Duration(1<<(attempt-1)) * time.Second
			slog.Warn("stream request retry", "attempt", attempt, "delay", delay, "error", lastErr)
			c.streamClient.CloseIdleConnections()
			time.Sleep(delay)
		}

		httpReq, err := http.NewRequest(req.Method, req.URL, bytes.NewReader(req.Body))
		if err != nil {
			return 0, nil, nil, fmt.Errorf("create request: %w", err)
		}
		for k, v := range req.Headers {
			httpReq.Header[k] = v
		}

		resp, err := c.streamClient.Do(httpReq)
		if err != nil {
			lastErr = err
			if attempt < maxRetries && isRetryableConnError(err) {
				continue
			}
			return 0, nil, nil, fmt.Errorf("do stream request: %w", err)
		}

		return resp.StatusCode, resp.Header, resp.Body, nil
	}

	return 0, nil, nil, fmt.Errorf("do stream request after %d retries: %w", maxRetries, lastErr)
}

func isRetryableConnError(err error) bool {
	if err == io.EOF {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "EOF") || strings.Contains(msg, "connection reset")
}
