package anthropic_bedrock

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"nexus-proxy-for-trae/internal/plugin"
)

func (c *converter) ConvertResponse(ctx context.Context, statusCode int, headers http.Header,
	body []byte, originalReq *http.Request) (*plugin.ConvertedResponse, error) {

	// If the upstream returned an error, convert to Anthropic error format
	if statusCode >= 400 {
		return convertErrorResponse(statusCode, body)
	}

	var bedrockResp BedrockConverseResponse
	if err := json.Unmarshal(body, &bedrockResp); err != nil {
		return nil, fmt.Errorf("unmarshal bedrock response: %w", err)
	}

	// Extract model from original request body for the response
	model := extractModelFromRequest(originalReq)

	anthropicResp := convertBedrockToAnthropic(&bedrockResp, model)

	respBody, err := json.Marshal(anthropicResp)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic response: %w", err)
	}

	respHeaders := http.Header{}
	respHeaders.Set("Content-Type", "application/json")

	return &plugin.ConvertedResponse{
		StatusCode: 200,
		Headers:    respHeaders,
		Body:       respBody,
	}, nil
}

func convertBedrockToAnthropic(resp *BedrockConverseResponse, model string) *AnthropicResponse {
	anthropicResp := &AnthropicResponse{
		ID:   generateMessageID(),
		Type: "message",
		Role: resp.Output.Message.Role,
		Usage: AnthropicUsage{
			InputTokens:  resp.Usage.InputTokens,
			OutputTokens: resp.Usage.OutputTokens,
		},
		Model: model,
	}

	// Convert stop reason
	if resp.StopReason != "" {
		reason := convertStopReason(resp.StopReason)
		anthropicResp.StopReason = &reason
	}

	// Convert content blocks
	for _, block := range resp.Output.Message.Content {
		if block.Text != nil {
			anthropicResp.Content = append(anthropicResp.Content, AnthropicResponseBlock{
				Type: "text",
				Text: *block.Text,
			})
		}
		if block.ToolUse != nil {
			anthropicResp.Content = append(anthropicResp.Content, AnthropicResponseBlock{
				Type:  "tool_use",
				ID:    block.ToolUse.ToolUseID,
				Name:  block.ToolUse.Name,
				Input: block.ToolUse.Input,
			})
		}
	}

	if anthropicResp.Content == nil {
		anthropicResp.Content = []AnthropicResponseBlock{}
	}

	return anthropicResp
}

func convertStopReason(bedrockReason string) string {
	switch bedrockReason {
	case "end_turn":
		return "end_turn"
	case "max_tokens":
		return "max_tokens"
	case "stop_sequence":
		return "stop_sequence"
	case "tool_use":
		return "tool_use"
	default:
		return "end_turn"
	}
}

func convertErrorResponse(statusCode int, body []byte) (*plugin.ConvertedResponse, error) {
	errType := mapHTTPStatusToErrorType(statusCode)

	// Try to extract a message from the upstream error
	message := string(body)
	var upstreamErr map[string]interface{}
	if json.Unmarshal(body, &upstreamErr) == nil {
		if msg, ok := upstreamErr["message"].(string); ok {
			message = msg
		}
	}

	anthropicErr := AnthropicError{
		Type: "error",
		Error: AnthropicErrorDetail{
			Type:    errType,
			Message: message,
		},
	}

	respBody, err := json.Marshal(anthropicErr)
	if err != nil {
		return nil, fmt.Errorf("marshal error response: %w", err)
	}

	respHeaders := http.Header{}
	respHeaders.Set("Content-Type", "application/json")

	return &plugin.ConvertedResponse{
		StatusCode: statusCode,
		Headers:    respHeaders,
		Body:       respBody,
	}, nil
}

func mapHTTPStatusToErrorType(statusCode int) string {
	switch {
	case statusCode == 400:
		return "invalid_request_error"
	case statusCode == 401:
		return "authentication_error"
	case statusCode == 403:
		return "permission_error"
	case statusCode == 404:
		return "not_found_error"
	case statusCode == 429:
		return "rate_limit_error"
	default:
		return "api_error"
	}
}

func generateMessageID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return "msg_" + hex.EncodeToString(b)
}

func extractModelFromRequest(r *http.Request) string {
	if r == nil || r.Body == nil {
		return ""
	}
	// The model was already extracted during request conversion.
	// We store it in the request context or header for retrieval.
	if model := r.Header.Get("X-Original-Model"); model != "" {
		return model
	}
	return ""
}
