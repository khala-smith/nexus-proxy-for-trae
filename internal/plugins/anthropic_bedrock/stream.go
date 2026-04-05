package anthropic_bedrock

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"nexus-proxy-for-trae/internal/eventstream"
	"nexus-proxy-for-trae/internal/plugin"
)

// streamConverter implements plugin.StreamingConverter.
type streamConverter struct {
	conv *converter
}

func (s *streamConverter) ConvertRequest(ctx context.Context, r *http.Request) (*plugin.ConvertedRequest, error) {
	return s.conv.ConvertRequest(ctx, r)
}

func (s *streamConverter) ConvertStream(ctx context.Context, upstreamStatus int, upstreamHeaders http.Header,
	upstreamBody io.Reader, w http.ResponseWriter, originalReq *http.Request) error {

	if upstreamStatus >= 400 {
		// Read the full error body and convert
		body, err := io.ReadAll(upstreamBody)
		if err != nil {
			return fmt.Errorf("read error body: %w", err)
		}
		resp, err := convertErrorResponse(upstreamStatus, body)
		if err != nil {
			return err
		}
		for k, v := range resp.Headers {
			for _, vv := range v {
				w.Header().Set(k, vv)
			}
		}
		w.WriteHeader(resp.StatusCode)
		w.Write(resp.Body)
		return nil
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("response writer does not support flushing")
	}

	model := ""
	if originalReq != nil {
		model = originalReq.Header.Get("X-Original-Model")
	}

	// Wrap in bufio to peek at first bytes for debugging
	bufReader := bufio.NewReaderSize(upstreamBody, 65536)
	peekBytes, _ := bufReader.Peek(64)
	fmt.Printf("\n========== RAW UPSTREAM BYTES (first 64) ==========\n")
	fmt.Printf("  Hex: %s\n", hex.EncodeToString(peekBytes))
	fmt.Printf("  Str: %q\n", string(peekBytes))

	decoder := eventstream.NewDecoder(bufReader)

	state := &streamState{
		messageID: generateMessageID(),
		model:     model,
	}

	for {
		msg, err := decoder.Decode()
		if err == io.EOF {
			break
		}
		if err != nil {
			if state.completed {
				// Stream already finished (messageStop sent), ignore connection teardown errors
				slog.Info("stream completed, ignoring post-completion error", "error", err)
				break
			}
			// If we already sent some content, gracefully close the stream
			// instead of sending an error (likely upstream timeout / TLS teardown)
			if state.started {
				slog.Warn("stream interrupted after partial content, closing gracefully", "error", err)
				// Close current content block
				writeSSE(w, "content_block_stop", mustJSON(map[string]interface{}{
					"type":  "content_block_stop",
					"index": state.blockIndex,
				}))
				flusher.Flush()
				// Send message_delta with stop reason
				writeSSE(w, "message_delta", mustJSON(map[string]interface{}{
					"type": "message_delta",
					"delta": map[string]interface{}{
						"stop_reason":   "end_turn",
						"stop_sequence": nil,
					},
					"usage": map[string]interface{}{
						"output_tokens": state.outputTokens,
					},
				}))
				flusher.Flush()
				// Send message_stop
				writeSSE(w, "message_stop", mustJSON(map[string]interface{}{
					"type": "message_stop",
				}))
				flusher.Flush()
				return nil
			}
			slog.Error("decode event stream", "error", err)
			writeSSEError(w, flusher, "api_error", "failed to decode upstream event stream")
			return nil
		}

		eventType := msg.Headers[":event-type"].String()
		messageType := msg.Headers[":message-type"].String()

		if messageType == "exception" || messageType == "error" {
			exceptionType := msg.Headers[":exception-type"].String()
			slog.Error("upstream exception", "type", exceptionType, "payload", string(msg.Payload))
			writeSSEError(w, flusher, "api_error", string(msg.Payload))
			return nil
		}

		if err := handleStreamEvent(w, flusher, state, eventType, msg.Payload); err != nil {
			slog.Error("handle stream event", "event", eventType, "error", err)
			return nil
		}
	}

	return nil
}

type streamState struct {
	messageID    string
	model        string
	inputTokens  int
	outputTokens int
	blockIndex   int
	started      bool
	completed    bool
}

func handleStreamEvent(w http.ResponseWriter, flusher http.Flusher, state *streamState, eventType string, payload []byte) error {
	switch eventType {
	case "messageStart":
		var start StreamMessageStart
		if err := json.Unmarshal(payload, &start); err != nil {
			return fmt.Errorf("unmarshal messageStart: %w", err)
		}

		// Emit message_start
		writeSSE(w, "message_start", mustJSON(map[string]interface{}{
			"type": "message_start",
			"message": map[string]interface{}{
				"id":            state.messageID,
				"type":          "message",
				"role":          start.Role,
				"content":       []interface{}{},
				"model":         state.model,
				"stop_reason":   nil,
				"stop_sequence": nil,
				"usage": map[string]interface{}{
					"input_tokens":  0,
					"output_tokens": 0,
				},
			},
		}))
		flusher.Flush()

		// Emit content_block_start for first block
		state.blockIndex = 0
		writeSSE(w, "content_block_start", mustJSON(map[string]interface{}{
			"type":  "content_block_start",
			"index": 0,
			"content_block": map[string]interface{}{
				"type": "text",
				"text": "",
			},
		}))
		flusher.Flush()

		// Emit ping
		writeSSE(w, "ping", mustJSON(map[string]interface{}{
			"type": "ping",
		}))
		flusher.Flush()

		state.started = true

	case "contentBlockStart":
		var start StreamContentBlockStart
		if err := json.Unmarshal(payload, &start); err != nil {
			return fmt.Errorf("unmarshal contentBlockStart: %w", err)
		}

		idx := start.ContentBlockIndex
		state.blockIndex = idx

		// Determine block type from the start field
		blockType := "text"
		block := map[string]interface{}{
			"type": "text",
			"text": "",
		}
		if start.Start != nil {
			if _, ok := start.Start["toolUse"]; ok {
				blockType = "tool_use"
				toolUse := start.Start["toolUse"]
				if tu, ok := toolUse.(map[string]interface{}); ok {
					block = map[string]interface{}{
						"type":  blockType,
						"id":    tu["toolUseId"],
						"name":  tu["name"],
						"input": map[string]interface{}{},
					}
				}
			}
		}

		writeSSE(w, "content_block_start", mustJSON(map[string]interface{}{
			"type":          "content_block_start",
			"index":         idx,
			"content_block": block,
		}))
		flusher.Flush()

	case "contentBlockDelta":
		var delta StreamContentBlockDelta
		if err := json.Unmarshal(payload, &delta); err != nil {
			return fmt.Errorf("unmarshal contentBlockDelta: %w", err)
		}

		idx := delta.ContentBlockIndex

		// Determine delta type
		anthropicDelta := map[string]interface{}{}
		if text, ok := delta.Delta["text"]; ok {
			anthropicDelta["type"] = "text_delta"
			anthropicDelta["text"] = text
		} else if partial, ok := delta.Delta["toolUse"]; ok {
			anthropicDelta["type"] = "input_json_delta"
			if tu, ok := partial.(map[string]interface{}); ok {
				if input, ok := tu["input"]; ok {
					anthropicDelta["partial_json"] = input
				}
			}
		}

		writeSSE(w, "content_block_delta", mustJSON(map[string]interface{}{
			"type":  "content_block_delta",
			"index": idx,
			"delta": anthropicDelta,
		}))
		flusher.Flush()

	case "contentBlockStop":
		var stop StreamContentBlockStop
		if err := json.Unmarshal(payload, &stop); err != nil {
			return fmt.Errorf("unmarshal contentBlockStop: %w", err)
		}

		writeSSE(w, "content_block_stop", mustJSON(map[string]interface{}{
			"type":  "content_block_stop",
			"index": stop.ContentBlockIndex,
		}))
		flusher.Flush()

	case "metadata":
		var meta StreamMetadata
		if err := json.Unmarshal(payload, &meta); err != nil {
			return fmt.Errorf("unmarshal metadata: %w", err)
		}
		state.inputTokens = meta.Usage.InputTokens
		state.outputTokens = meta.Usage.OutputTokens

	case "messageStop":
		var stop StreamMessageStop
		if err := json.Unmarshal(payload, &stop); err != nil {
			return fmt.Errorf("unmarshal messageStop: %w", err)
		}

		stopReason := convertStopReason(stop.StopReason)

		// Emit message_delta with stop_reason and usage
		writeSSE(w, "message_delta", mustJSON(map[string]interface{}{
			"type": "message_delta",
			"delta": map[string]interface{}{
				"stop_reason":   stopReason,
				"stop_sequence": nil,
			},
			"usage": map[string]interface{}{
				"output_tokens": state.outputTokens,
			},
		}))
		flusher.Flush()

		// Emit message_stop
		writeSSE(w, "message_stop", mustJSON(map[string]interface{}{
			"type": "message_stop",
		}))
		flusher.Flush()

		state.completed = true
	}

	return nil
}

func writeSSE(w http.ResponseWriter, event string, data []byte) {
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(data))
}

func writeSSEError(w http.ResponseWriter, flusher http.Flusher, errType, message string) {
	data := mustJSON(AnthropicError{
		Type: "error",
		Error: AnthropicErrorDetail{
			Type:    errType,
			Message: message,
		},
	})
	writeSSE(w, "error", data)
	flusher.Flush()
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}
