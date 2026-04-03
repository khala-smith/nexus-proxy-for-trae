package anthropic_bedrock

import (
	"encoding/json"
	"testing"
)

func TestConvertSimpleTextRequest(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 1024,
		Messages: []AnthropicMsg{
			{
				Role:    "user",
				Content: json.RawMessage(`"Hello, world!"`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("convertAnthropicToBedrock() error: %v", err)
	}

	if len(bedrock.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(bedrock.Messages))
	}

	msg := bedrock.Messages[0]
	if msg.Role != "user" {
		t.Errorf("role = %q, want %q", msg.Role, "user")
	}
	if len(msg.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(msg.Content))
	}
	if msg.Content[0].Text == nil || *msg.Content[0].Text != "Hello, world!" {
		t.Errorf("text = %v, want %q", msg.Content[0].Text, "Hello, world!")
	}

	if bedrock.InferenceConfig == nil || bedrock.InferenceConfig.MaxTokens != 1024 {
		t.Errorf("maxTokens = %v, want 1024", bedrock.InferenceConfig)
	}
}

func TestConvertArrayContentBlocks(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 512,
		Messages: []AnthropicMsg{
			{
				Role:    "user",
				Content: json.RawMessage(`[{"type":"text","text":"Hello"},{"type":"text","text":"World"}]`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if len(bedrock.Messages[0].Content) != 2 {
		t.Fatalf("expected 2 content blocks, got %d", len(bedrock.Messages[0].Content))
	}

	if *bedrock.Messages[0].Content[0].Text != "Hello" {
		t.Errorf("first block text = %q, want %q", *bedrock.Messages[0].Content[0].Text, "Hello")
	}
	if *bedrock.Messages[0].Content[1].Text != "World" {
		t.Errorf("second block text = %q, want %q", *bedrock.Messages[0].Content[1].Text, "World")
	}
}

func TestConvertSystemString(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 256,
		System:    json.RawMessage(`"You are a helpful assistant."`),
		Messages: []AnthropicMsg{
			{Role: "user", Content: json.RawMessage(`"Hi"`)},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if len(bedrock.System) != 1 {
		t.Fatalf("expected 1 system block, got %d", len(bedrock.System))
	}
	if bedrock.System[0].Text != "You are a helpful assistant." {
		t.Errorf("system text = %q, want %q", bedrock.System[0].Text, "You are a helpful assistant.")
	}
}

func TestConvertSystemArray(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 256,
		System:    json.RawMessage(`[{"type":"text","text":"System prompt 1"},{"type":"text","text":"System prompt 2"}]`),
		Messages: []AnthropicMsg{
			{Role: "user", Content: json.RawMessage(`"Hi"`)},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if len(bedrock.System) != 2 {
		t.Fatalf("expected 2 system blocks, got %d", len(bedrock.System))
	}
	if bedrock.System[0].Text != "System prompt 1" {
		t.Errorf("system[0] = %q, want %q", bedrock.System[0].Text, "System prompt 1")
	}
}

func TestConvertInferenceConfig(t *testing.T) {
	temp := 0.7
	topP := 0.9
	topK := 40

	req := &AnthropicRequest{
		Model:         "claude-sonnet-4",
		MaxTokens:     2048,
		Temperature:   &temp,
		TopP:          &topP,
		TopK:          &topK,
		StopSequences: []string{"\n\n"},
		Messages: []AnthropicMsg{
			{Role: "user", Content: json.RawMessage(`"Test"`)},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	cfg := bedrock.InferenceConfig
	if cfg.MaxTokens != 2048 {
		t.Errorf("maxTokens = %d, want 2048", cfg.MaxTokens)
	}
	if cfg.Temperature == nil || *cfg.Temperature != 0.7 {
		t.Errorf("temperature = %v, want 0.7", cfg.Temperature)
	}
	if cfg.TopP == nil || *cfg.TopP != 0.9 {
		t.Errorf("topP = %v, want 0.9", cfg.TopP)
	}
	if len(cfg.StopSequences) != 1 || cfg.StopSequences[0] != "\n\n" {
		t.Errorf("stopSequences = %v, want [\\n\\n]", cfg.StopSequences)
	}

	// top_k should be in additionalModelRequestFields
	if bedrock.AdditionalModelRequestFields == nil {
		t.Fatal("additionalModelRequestFields is nil")
	}
	if bedrock.AdditionalModelRequestFields["top_k"] != 40 {
		t.Errorf("top_k = %v, want 40", bedrock.AdditionalModelRequestFields["top_k"])
	}
}

func TestConvertToolUse(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 1024,
		Messages: []AnthropicMsg{
			{
				Role: "assistant",
				Content: json.RawMessage(`[{"type":"tool_use","id":"toolu_123","name":"get_weather","input":{"location":"SF"}}]`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	block := bedrock.Messages[0].Content[0]
	if block.ToolUse == nil {
		t.Fatal("expected toolUse block")
	}
	if block.ToolUse.ToolUseID != "toolu_123" {
		t.Errorf("toolUseId = %q, want %q", block.ToolUse.ToolUseID, "toolu_123")
	}
	if block.ToolUse.Name != "get_weather" {
		t.Errorf("name = %q, want %q", block.ToolUse.Name, "get_weather")
	}
}

func TestConvertToolResult(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 1024,
		Messages: []AnthropicMsg{
			{
				Role: "user",
				Content: json.RawMessage(`[{"type":"tool_result","tool_use_id":"toolu_123","content":"72°F and sunny"}]`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	block := bedrock.Messages[0].Content[0]
	if block.ToolResult == nil {
		t.Fatal("expected toolResult block")
	}
	if block.ToolResult.ToolUseID != "toolu_123" {
		t.Errorf("toolUseId = %q, want %q", block.ToolResult.ToolUseID, "toolu_123")
	}
	if len(block.ToolResult.Content) != 1 || *block.ToolResult.Content[0].Text != "72°F and sunny" {
		t.Errorf("content = %v, want [{text: '72°F and sunny'}]", block.ToolResult.Content)
	}
}

func TestConvertTools(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 1024,
		Tools: []AnthropicTool{
			{
				Name:        "get_weather",
				Description: "Get weather for a location",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"location":{"type":"string"}},"required":["location"]}`),
			},
		},
		Messages: []AnthropicMsg{
			{Role: "user", Content: json.RawMessage(`"What's the weather?"`)},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if bedrock.ToolConfig == nil {
		t.Fatal("toolConfig is nil")
	}
	if len(bedrock.ToolConfig.Tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(bedrock.ToolConfig.Tools))
	}
	tool := bedrock.ToolConfig.Tools[0]
	if tool.ToolSpec.Name != "get_weather" {
		t.Errorf("tool name = %q, want %q", tool.ToolSpec.Name, "get_weather")
	}
}

func TestConvertContentBlockWithoutType(t *testing.T) {
	// Some clients (e.g. Trae) send content blocks without "type" field
	req := &AnthropicRequest{
		Model:     "claude-opus-4.6",
		MaxTokens: 1024,
		Messages: []AnthropicMsg{
			{
				Role:    "user",
				Content: json.RawMessage(`[{"text":"Hello, Claude"}]`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	if len(bedrock.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(bedrock.Messages))
	}
	block := bedrock.Messages[0].Content[0]
	if block.Text == nil || *block.Text != "Hello, Claude" {
		t.Errorf("text = %v, want %q", block.Text, "Hello, Claude")
	}
}

func TestConvertImage(t *testing.T) {
	req := &AnthropicRequest{
		Model:     "claude-sonnet-4",
		MaxTokens: 1024,
		Messages: []AnthropicMsg{
			{
				Role: "user",
				Content: json.RawMessage(`[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBOR..."}}]`),
			},
		},
	}

	bedrock, err := convertAnthropicToBedrock(req)
	if err != nil {
		t.Fatalf("error: %v", err)
	}

	block := bedrock.Messages[0].Content[0]
	if block.Image == nil {
		t.Fatal("expected image block")
	}
	if block.Image.Format != "png" {
		t.Errorf("format = %q, want %q", block.Image.Format, "png")
	}
	if block.Image.Source.Bytes != "iVBOR..." {
		t.Errorf("bytes = %q, want %q", block.Image.Source.Bytes, "iVBOR...")
	}
}
