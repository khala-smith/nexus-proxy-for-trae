package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"nexus-proxy-for-trae/internal/config"
	"nexus-proxy-for-trae/internal/middleware"
	"nexus-proxy-for-trae/internal/plugin"
	"nexus-proxy-for-trae/internal/plugins/anthropic_bedrock"
	"nexus-proxy-for-trae/internal/transport"
)

// Server is the main HTTP server.
type Server struct {
	cfg    *config.Config
	client *transport.Client
	srv    *http.Server
}

// New creates a new Server.
func New(cfg *config.Config) *Server {
	s := &Server{
		cfg:    cfg,
		client: transport.NewClient(cfg.Nexus.Timeout, cfg.Nexus.TLSSkipVerify),
	}

	// Register the anthropic-bedrock plugin
	abPlugin := anthropic_bedrock.New(&cfg.Nexus)
	plugin.Register(abPlugin)

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/messages", s.handleProxy)
	mux.HandleFunc("/health", s.handleHealth)

	handler := middleware.Logging(mux)

	s.srv = &http.Server{
		Addr:         cfg.Server.Listen,
		Handler:      handler,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	return s
}

// Run starts the server and blocks until the context is cancelled.
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		slog.Info("server starting", "listen", s.cfg.Server.Listen)
		if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		slog.Info("shutting down server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	// Log full inbound request
	fmt.Println("\n========== INBOUND REQUEST ==========")
	fmt.Printf("  Method: %s\n  URL:    %s\n  Remote: %s\n", r.Method, r.URL.String(), r.RemoteAddr)
	fmt.Println("  Headers:")
	for k, v := range r.Header {
		if len(v) == 1 {
			fmt.Printf("    %s: %s\n", k, v[0])
		} else {
			fmt.Printf("    %s: %v\n", k, v)
		}
	}

	p, ok := plugin.Resolve(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found_error", "route not found")
		return
	}

	// Check for API key
	if _, ok := transport.ExtractAPIKey(r); !ok {
		writeError(w, http.StatusUnauthorized, "authentication_error", "missing API key")
		return
	}

	// Peek at the body to detect streaming
	isStream, err := detectStream(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", fmt.Sprintf("invalid request body: %v", err))
		return
	}

	// Log inbound body
	if bodyBytes, err := io.ReadAll(r.Body); err == nil {
		fmt.Println("  Body:")
		fmt.Println(prettyJSON(bodyBytes))
		r.Body.Close()
		r.Body = io.NopCloser(NewBytesReader(bodyBytes))
	}

	// Store original model in header for response conversion
	storeModelInHeader(r)

	if isStream {
		s.handleStream(w, r, p)
	} else {
		s.handleNonStream(w, r, p)
	}
}

func (s *Server) handleNonStream(w http.ResponseWriter, r *http.Request, p plugin.Plugin) {
	conv := p.Converter()

	converted, err := conv.ConvertRequest(r.Context(), r)
	if err != nil {
		slog.Error("convert request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	// Log full outbound request
	fmt.Println("\n========== OUTBOUND REQUEST ==========")
	fmt.Printf("  Method: %s\n  URL:    %s\n", converted.Method, converted.URL)
	fmt.Println("  Headers:")
	for k, v := range converted.Headers {
		if len(v) == 1 {
			fmt.Printf("    %s: %s\n", k, v[0])
		} else {
			fmt.Printf("    %s: %v\n", k, v)
		}
	}
	fmt.Println("  Body:")
	fmt.Println(prettyJSON(converted.Body))

	statusCode, headers, body, err := s.client.Do(converted)
	if err != nil {
		slog.Error("upstream request", "error", err)
		writeError(w, http.StatusBadGateway, "api_error", "upstream request failed")
		return
	}

	// Log upstream response
	fmt.Println("\n========== UPSTREAM RESPONSE ==========")
	fmt.Printf("  Status: %d\n", statusCode)
	fmt.Println("  Headers:")
	for k, v := range headers {
		if len(v) == 1 {
			fmt.Printf("    %s: %s\n", k, v[0])
		} else {
			fmt.Printf("    %s: %v\n", k, v)
		}
	}
	fmt.Println("  Body:")
	fmt.Println(prettyJSON(body))

	resp, err := conv.ConvertResponse(r.Context(), statusCode, headers, body, r)
	if err != nil {
		slog.Error("convert response", "error", err)
		writeError(w, http.StatusInternalServerError, "api_error", "failed to convert response")
		return
	}

	for k, v := range resp.Headers {
		for _, vv := range v {
			w.Header().Set(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	w.Write(resp.Body)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request, p plugin.Plugin) {
	sc := p.StreamConverter()

	converted, err := sc.ConvertRequest(r.Context(), r)
	if err != nil {
		slog.Error("convert stream request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	// Log full outbound request
	fmt.Println("\n========== OUTBOUND STREAM REQUEST ==========")
	fmt.Printf("  Method: %s\n  URL:    %s\n", converted.Method, converted.URL)
	fmt.Println("  Headers:")
	for k, v := range converted.Headers {
		if len(v) == 1 {
			fmt.Printf("    %s: %s\n", k, v[0])
		} else {
			fmt.Printf("    %s: %v\n", k, v)
		}
	}
	fmt.Println("  Body:")
	fmt.Println(prettyJSON(converted.Body))

	statusCode, headers, body, err := s.client.DoStream(converted)
	if err != nil {
		slog.Error("upstream stream request", "error", err)
		writeError(w, http.StatusBadGateway, "api_error", "upstream request failed")
		return
	}
	defer body.Close()

	fmt.Println("\n========== UPSTREAM STREAM RESPONSE ==========")
	fmt.Printf("  Status: %d\n", statusCode)
	fmt.Println("  Headers:")
	for k, v := range headers {
		if len(v) == 1 {
			fmt.Printf("    %s: %s\n", k, v[0])
		} else {
			fmt.Printf("    %s: %v\n", k, v)
		}
	}

	if err := sc.ConvertStream(r.Context(), statusCode, headers, body, w, r); err != nil {
		slog.Error("convert stream", "error", err)
	}
}

// detectStream peeks at the request body to check the "stream" field.
// It re-wraps the body so it can be read again.
func detectStream(r *http.Request) (bool, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return false, err
	}
	r.Body.Close()

	// Set the body back for re-reading
	r.Body = io.NopCloser(NewBytesReader(body))

	var peek struct {
		Stream bool `json:"stream"`
	}
	if err := json.Unmarshal(body, &peek); err != nil {
		return false, err
	}
	return peek.Stream, nil
}

// storeModelInHeader reads the model from the request body and stores it
// in a custom header for later use in response conversion.
func storeModelInHeader(r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	r.Body.Close()
	r.Body = io.NopCloser(NewBytesReader(body))

	var peek struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &peek) == nil && peek.Model != "" {
		r.Header.Set("X-Original-Model", peek.Model)
	}
}

func writeError(w http.ResponseWriter, statusCode int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"type": "error",
		"error": map[string]interface{}{
			"type":    errType,
			"message": message,
		},
	})
}

// BytesReader is a simple wrapper around a byte slice that implements io.Reader.
type BytesReader struct {
	data   []byte
	offset int
}

func NewBytesReader(data []byte) *BytesReader {
	return &BytesReader{data: data}
}

func (r *BytesReader) Read(p []byte) (int, error) {
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.offset:])
	r.offset += n
	return n, nil
}

func prettyJSON(data []byte) string {
	var obj interface{}
	if json.Unmarshal(data, &obj) == nil {
		if pretty, err := json.MarshalIndent(obj, "    ", "  "); err == nil {
			return "    " + string(pretty)
		}
	}
	return "    " + string(data)
}
