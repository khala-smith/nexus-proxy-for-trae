package anthropic_bedrock

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConvertBedrockToAnthropic(t *testing.T) {
	text := "Hello! How can I help you?"
	bedrockResp := &BedrockConverseResponse{
		Output: BedrockOutput{
			Message: BedrockMsg{
				Role: "assistant",
				Content: []BedrockContentBlock{
					{Text: &text},
				},
			},
		},
		StopReason: "end_turn",
		Usage: BedrockUsage{
			InputTokens:  10,
			OutputTokens: 20,
			TotalTokens:  30,
		},
	}

	resp := convertBedrockToAnthropic(bedrockResp, "claude-sonnet-4")

	if !strings.HasPrefix(resp.ID, "msg_") {
		t.Errorf("ID should start with msg_, got %q", resp.ID)
	}
	if resp.Type != "message" {
		t.Errorf("type = %q, want %q", resp.Type, "message")
	}
	if resp.Role != "assistant" {
		t.Errorf("role = %q, want %q", resp.Role, "assistant")
	}
	if resp.Model != "claude-sonnet-4" {
		t.Errorf("model = %q, want %q", resp.Model, "claude-sonnet-4")
	}
	if resp.StopReason == nil || *resp.StopReason != "end_turn" {
		t.Errorf("stop_reason = %v, want 'end_turn'", resp.StopReason)
	}
	if resp.Usage.InputTokens != 10 {
		t.Errorf("input_tokens = %d, want 10", resp.Usage.InputTokens)
	}
	if resp.Usage.OutputTokens != 20 {
		t.Errorf("output_tokens = %d, want 20", resp.Usage.OutputTokens)
	}
	if len(resp.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(resp.Content))
	}
	if resp.Content[0].Type != "text" {
		t.Errorf("content type = %q, want %q", resp.Content[0].Type, "text")
	}
	if resp.Content[0].Text != "Hello! How can I help you?" {
		t.Errorf("content text = %q", resp.Content[0].Text)
	}
}

func TestConvertBedrockToolUseResponse(t *testing.T) {
	text := "Let me check the weather."
	bedrockResp := &BedrockConverseResponse{
		Output: BedrockOutput{
			Message: BedrockMsg{
				Role: "assistant",
				Content: []BedrockContentBlock{
					{Text: &text},
					{
						ToolUse: &BedrockToolUse{
							ToolUseID: "toolu_abc",
							Name:      "get_weather",
							Input:     json.RawMessage(`{"location":"SF"}`),
						},
					},
				},
			},
		},
		StopReason: "tool_use",
		Usage: BedrockUsage{
			InputTokens:  15,
			OutputTokens: 25,
		},
	}

	resp := convertBedrockToAnthropic(bedrockResp, "claude-sonnet-4")

	if len(resp.Content) != 2 {
		t.Fatalf("expected 2 content blocks, got %d", len(resp.Content))
	}

	if resp.Content[0].Type != "text" {
		t.Errorf("first block type = %q, want %q", resp.Content[0].Type, "text")
	}
	if resp.Content[1].Type != "tool_use" {
		t.Errorf("second block type = %q, want %q", resp.Content[1].Type, "tool_use")
	}
	if resp.Content[1].ID != "toolu_abc" {
		t.Errorf("tool_use id = %q, want %q", resp.Content[1].ID, "toolu_abc")
	}
	if resp.Content[1].Name != "get_weather" {
		t.Errorf("tool_use name = %q, want %q", resp.Content[1].Name, "get_weather")
	}

	if resp.StopReason == nil || *resp.StopReason != "tool_use" {
		t.Errorf("stop_reason = %v, want 'tool_use'", resp.StopReason)
	}
}

func TestConvertStopReason(t *testing.T) {
	tests := []struct {
		bedrock string
		want    string
	}{
		{"end_turn", "end_turn"},
		{"max_tokens", "max_tokens"},
		{"stop_sequence", "stop_sequence"},
		{"tool_use", "tool_use"},
		{"unknown", "end_turn"},
	}

	for _, tt := range tests {
		got := convertStopReason(tt.bedrock)
		if got != tt.want {
			t.Errorf("convertStopReason(%q) = %q, want %q", tt.bedrock, got, tt.want)
		}
	}
}

func TestConvertErrorResponse(t *testing.T) {
	body := []byte(`{"message":"Invalid model ID"}`)
	resp, err := convertErrorResponse(400, body)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if resp.StatusCode != 400 {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}

	var errResp AnthropicError
	if err := json.Unmarshal(resp.Body, &errResp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errResp.Type != "error" {
		t.Errorf("type = %q, want %q", errResp.Type, "error")
	}
	if errResp.Error.Type != "invalid_request_error" {
		t.Errorf("error type = %q, want %q", errResp.Error.Type, "invalid_request_error")
	}
}

func TestMapHTTPStatusToErrorType(t *testing.T) {
	tests := []struct {
		status int
		want   string
	}{
		{400, "invalid_request_error"},
		{401, "authentication_error"},
		{403, "permission_error"},
		{404, "not_found_error"},
		{429, "rate_limit_error"},
		{500, "api_error"},
		{502, "api_error"},
	}

	for _, tt := range tests {
		got := mapHTTPStatusToErrorType(tt.status)
		if got != tt.want {
			t.Errorf("mapHTTPStatusToErrorType(%d) = %q, want %q", tt.status, got, tt.want)
		}
	}
}
