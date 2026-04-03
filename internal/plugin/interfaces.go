package plugin

import (
	"context"
	"io"
	"net/http"
)

// ConvertedRequest holds the result of converting an inbound request
// to the backend format.
type ConvertedRequest struct {
	Method  string
	URL     string
	Headers http.Header
	Body    []byte
}

// ConvertedResponse holds the result of converting a backend response
// to the client-facing format.
type ConvertedResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

// Plugin is the interface every conversion plugin must implement.
type Plugin interface {
	Name() string
	Match(r *http.Request) bool
	Converter() RequestConverter
	StreamConverter() StreamingConverter
}

// RequestConverter handles non-streaming request/response conversion.
type RequestConverter interface {
	ConvertRequest(ctx context.Context, r *http.Request) (*ConvertedRequest, error)
	ConvertResponse(ctx context.Context, statusCode int, headers http.Header,
		body []byte, originalReq *http.Request) (*ConvertedResponse, error)
}

// StreamingConverter handles streaming request/response conversion.
type StreamingConverter interface {
	ConvertRequest(ctx context.Context, r *http.Request) (*ConvertedRequest, error)
	ConvertStream(ctx context.Context, upstreamStatus int, upstreamHeaders http.Header,
		upstreamBody io.Reader, w http.ResponseWriter, originalReq *http.Request) error
}
