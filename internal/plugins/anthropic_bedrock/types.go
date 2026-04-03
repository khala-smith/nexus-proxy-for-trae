package anthropic_bedrock

import "encoding/json"

// --- Anthropic Request Types ---

// AnthropicRequest is the inbound request in Anthropic Messages API format.
type AnthropicRequest struct {
	Model         string            `json:"model"`
	MaxTokens     int               `json:"max_tokens"`
	Messages      []AnthropicMsg    `json:"messages"`
	System        json.RawMessage   `json:"system,omitempty"`
	Temperature   *float64          `json:"temperature,omitempty"`
	TopP          *float64          `json:"top_p,omitempty"`
	TopK          *int              `json:"top_k,omitempty"`
	StopSequences []string          `json:"stop_sequences,omitempty"`
	Stream        bool              `json:"stream,omitempty"`
	Tools         []AnthropicTool   `json:"tools,omitempty"`
	Metadata      json.RawMessage   `json:"metadata,omitempty"`
}

// AnthropicMsg represents a single message in the Anthropic format.
type AnthropicMsg struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"` // string or []ContentBlock
}

// AnthropicContentBlock represents a content block in Anthropic format.
// Supports both Anthropic-native and OpenAI-style field names (tool_call_id, etc.)
type AnthropicContentBlock struct {
	Type   string          `json:"type"`
	Text   string          `json:"text,omitempty"`
	Source *ImageSource    `json:"source,omitempty"`
	ID     string          `json:"id,omitempty"`
	Name   string          `json:"name,omitempty"`
	Input  json.RawMessage `json:"input,omitempty"`
	// tool_result fields — Anthropic uses tool_use_id, OpenAI/Trae uses tool_call_id
	ToolUseID  string          `json:"tool_use_id,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"` // string or []ContentBlock for tool_result
	IsError    *bool           `json:"is_error,omitempty"`
	// OpenAI-style output field (alternative to content for tool results)
	Output string `json:"output,omitempty"`
}

// GetToolUseID returns the tool use ID, checking both Anthropic and OpenAI field names.
func (b *AnthropicContentBlock) GetToolUseID() string {
	if b.ToolUseID != "" {
		return b.ToolUseID
	}
	return b.ToolCallID
}

// ImageSource holds image data in Anthropic format.
type ImageSource struct {
	Type      string `json:"type"`       // "base64"
	MediaType string `json:"media_type"` // "image/png", etc.
	Data      string `json:"data"`
}

// AnthropicTool represents a tool definition in Anthropic format.
type AnthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// --- Bedrock Converse Request Types ---

// BedrockConverseRequest is the request sent to Nexus/Bedrock.
type BedrockConverseRequest struct {
	Messages                       []BedrockMsg             `json:"messages"`
	System                         []BedrockSystemBlock     `json:"system,omitempty"`
	InferenceConfig                *BedrockInferenceConfig  `json:"inferenceConfig,omitempty"`
	ToolConfig                     *BedrockToolConfig       `json:"toolConfig,omitempty"`
	AdditionalModelRequestFields   map[string]interface{}   `json:"additionalModelRequestFields,omitempty"`
}

// BedrockMsg represents a message in Bedrock Converse format.
type BedrockMsg struct {
	Role    string               `json:"role"`
	Content []BedrockContentBlock `json:"content"`
}

// BedrockContentBlock represents a content block in Bedrock format.
type BedrockContentBlock struct {
	Text       *string             `json:"text,omitempty"`
	Image      *BedrockImage       `json:"image,omitempty"`
	ToolUse    *BedrockToolUse     `json:"toolUse,omitempty"`
	ToolResult *BedrockToolResult  `json:"toolResult,omitempty"`
}

// BedrockImage holds image data in Bedrock format.
type BedrockImage struct {
	Format string            `json:"format"`
	Source BedrockImageSource `json:"source"`
}

// BedrockImageSource holds the image bytes.
type BedrockImageSource struct {
	Bytes string `json:"bytes"`
}

// BedrockToolUse represents a tool use block in Bedrock format.
type BedrockToolUse struct {
	ToolUseID string          `json:"toolUseId"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
}

// BedrockToolResult represents a tool result in Bedrock format.
type BedrockToolResult struct {
	ToolUseID string               `json:"toolUseId"`
	Content   []BedrockContentBlock `json:"content"`
	Status    string               `json:"status,omitempty"`
}

// BedrockSystemBlock is a system prompt block.
type BedrockSystemBlock struct {
	Text string `json:"text"`
}

// BedrockInferenceConfig holds inference parameters.
type BedrockInferenceConfig struct {
	MaxTokens     int      `json:"maxTokens"`
	Temperature   *float64 `json:"temperature,omitempty"`
	TopP          *float64 `json:"topP,omitempty"`
	StopSequences []string `json:"stopSequences,omitempty"`
}

// BedrockToolConfig holds tool configuration.
type BedrockToolConfig struct {
	Tools []BedrockToolDef `json:"tools"`
}

// BedrockToolDef is a tool definition wrapper.
type BedrockToolDef struct {
	ToolSpec *BedrockToolSpec `json:"toolSpec"`
}

// BedrockToolSpec is the actual tool specification.
type BedrockToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// --- Bedrock Converse Response Types ---

// BedrockConverseResponse is the non-streaming response from Nexus/Bedrock.
type BedrockConverseResponse struct {
	Output     BedrockOutput `json:"output"`
	StopReason string        `json:"stopReason"`
	Usage      BedrockUsage  `json:"usage"`
	Metrics    struct {
		LatencyMs int `json:"latencyMs"`
	} `json:"metrics"`
}

// BedrockOutput wraps the output message.
type BedrockOutput struct {
	Message BedrockMsg `json:"message"`
}

// BedrockUsage holds token usage info.
type BedrockUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
	TotalTokens  int `json:"totalTokens"`
}

// --- Anthropic Response Types ---

// AnthropicResponse is the non-streaming response in Anthropic format.
type AnthropicResponse struct {
	ID           string                    `json:"id"`
	Type         string                    `json:"type"`
	Role         string                    `json:"role"`
	Content      []AnthropicResponseBlock  `json:"content"`
	Model        string                    `json:"model"`
	StopReason   *string                   `json:"stop_reason"`
	StopSequence *string                   `json:"stop_sequence"`
	Usage        AnthropicUsage            `json:"usage"`
}

// AnthropicResponseBlock is a content block in the response.
type AnthropicResponseBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

// AnthropicUsage holds token usage in Anthropic format.
type AnthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// --- Anthropic Error Types ---

// AnthropicError is the error response format.
type AnthropicError struct {
	Type  string              `json:"type"`
	Error AnthropicErrorDetail `json:"error"`
}

// AnthropicErrorDetail holds error details.
type AnthropicErrorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// --- Bedrock Streaming Event Types ---

// StreamMessageStart is the payload of a messageStart event.
type StreamMessageStart struct {
	Role string `json:"role"`
}

// StreamContentBlockStart is the payload of a contentBlockStart event.
type StreamContentBlockStart struct {
	ContentBlockIndex int                    `json:"contentBlockIndex"`
	Start             map[string]interface{} `json:"start"`
}

// StreamContentBlockDelta is the payload of a contentBlockDelta event.
type StreamContentBlockDelta struct {
	ContentBlockIndex int                    `json:"contentBlockIndex"`
	Delta             map[string]interface{} `json:"delta"`
}

// StreamContentBlockStop is the payload of a contentBlockStop event.
type StreamContentBlockStop struct {
	ContentBlockIndex int `json:"contentBlockIndex"`
}

// StreamMessageStop is the payload of a messageStop event.
type StreamMessageStop struct {
	StopReason string `json:"stopReason"`
}

// StreamMetadata is the payload of a metadata event.
type StreamMetadata struct {
	Usage   BedrockUsage `json:"usage"`
	Metrics struct {
		LatencyMs int `json:"latencyMs"`
	} `json:"metrics"`
}
