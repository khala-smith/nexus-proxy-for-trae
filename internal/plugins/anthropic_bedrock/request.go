package anthropic_bedrock

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"nexus-proxy-for-trae/internal/config"
	"nexus-proxy-for-trae/internal/plugin"
	"nexus-proxy-for-trae/internal/transport"
)

// converter implements both plugin.RequestConverter and the request
// conversion part of plugin.StreamingConverter.
type converter struct {
	cfg *config.NexusConfig
}

func (c *converter) ConvertRequest(ctx context.Context, r *http.Request) (*plugin.ConvertedRequest, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	defer r.Body.Close()

	var req AnthropicRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("unmarshal request: %w", err)
	}

	apiKey, ok := transport.ExtractAPIKey(r)
	if !ok {
		return nil, fmt.Errorf("missing API key")
	}

	bedrockReq, err := convertAnthropicToBedrock(&req)
	if err != nil {
		return nil, fmt.Errorf("convert request: %w", err)
	}

	bedrockBody, err := json.Marshal(bedrockReq)
	if err != nil {
		return nil, fmt.Errorf("marshal bedrock request: %w", err)
	}

	// Determine URL path based on stream flag
	pathTemplate := c.cfg.ConversePath
	if req.Stream {
		pathTemplate = c.cfg.ConverseStreamPath
	}
	urlPath := strings.ReplaceAll(pathTemplate, "{model}", req.Model)
	fullURL := c.cfg.BaseURL + urlPath

	headers := http.Header{}
	headers.Set("Content-Type", "application/json")
	headers["api-key"] = []string{apiKey}

	return &plugin.ConvertedRequest{
		Method:  "POST",
		URL:     fullURL,
		Headers: headers,
		Body:    bedrockBody,
	}, nil
}

func convertAnthropicToBedrock(req *AnthropicRequest) (*BedrockConverseRequest, error) {
	bedrockReq := &BedrockConverseRequest{}

	// Convert messages, merging consecutive messages with the same role
	// (Bedrock Converse requires strictly alternating user/assistant roles)
	for _, msg := range req.Messages {
		bedrockMsg, err := convertMessage(msg)
		if err != nil {
			return nil, fmt.Errorf("convert message: %w", err)
		}

		n := len(bedrockReq.Messages)
		if n > 0 && bedrockReq.Messages[n-1].Role == bedrockMsg.Role {
			// Merge content blocks into the previous message
			bedrockReq.Messages[n-1].Content = append(bedrockReq.Messages[n-1].Content, bedrockMsg.Content...)
		} else {
			bedrockReq.Messages = append(bedrockReq.Messages, *bedrockMsg)
		}
	}

	// Convert system prompt
	if len(req.System) > 0 {
		system, err := convertSystem(req.System)
		if err != nil {
			return nil, fmt.Errorf("convert system: %w", err)
		}
		bedrockReq.System = system
	}

	// Convert inference config
	bedrockReq.InferenceConfig = &BedrockInferenceConfig{
		MaxTokens: req.MaxTokens,
	}
	if req.Temperature != nil {
		bedrockReq.InferenceConfig.Temperature = req.Temperature
	}
	if req.TopP != nil {
		bedrockReq.InferenceConfig.TopP = req.TopP
	}
	if len(req.StopSequences) > 0 {
		bedrockReq.InferenceConfig.StopSequences = req.StopSequences
	}

	// top_k goes into additionalModelRequestFields
	if req.TopK != nil {
		bedrockReq.AdditionalModelRequestFields = map[string]interface{}{
			"top_k": *req.TopK,
		}
	}

	// Convert tools
	if len(req.Tools) > 0 {
		bedrockReq.ToolConfig = convertTools(req.Tools)
	}

	return bedrockReq, nil
}

func convertMessage(msg AnthropicMsg) (*BedrockMsg, error) {
	bedrockMsg := &BedrockMsg{
		Role: msg.Role,
	}

	// Content can be a string or an array of content blocks
	var contentStr string
	if err := json.Unmarshal(msg.Content, &contentStr); err == nil {
		// Simple string content
		text := contentStr
		bedrockMsg.Content = []BedrockContentBlock{
			{Text: &text},
		}
		return bedrockMsg, nil
	}

	// Array of content blocks
	var blocks []AnthropicContentBlock
	if err := json.Unmarshal(msg.Content, &blocks); err != nil {
		return nil, fmt.Errorf("unmarshal content blocks: %w", err)
	}

	for _, block := range blocks {
		converted, err := convertContentBlock(block)
		if err != nil {
			return nil, err
		}
		bedrockMsg.Content = append(bedrockMsg.Content, *converted)
	}

	return bedrockMsg, nil
}

func convertContentBlock(block AnthropicContentBlock) (*BedrockContentBlock, error) {
	// Infer type from fields if not explicitly set
	blockType := block.Type
	if blockType == "" {
		switch {
		case block.Text != "":
			blockType = "text"
		case block.Source != nil:
			blockType = "image"
		case block.Name != "" && block.Input != nil:
			blockType = "tool_use"
		case block.GetToolUseID() != "":
			blockType = "tool_result"
		}
	}

	switch blockType {
	case "text":
		text := block.Text
		return &BedrockContentBlock{Text: &text}, nil

	case "image":
		if block.Source == nil {
			return nil, fmt.Errorf("image block missing source")
		}
		format := extractImageFormat(block.Source.MediaType)
		return &BedrockContentBlock{
			Image: &BedrockImage{
				Format: format,
				Source: BedrockImageSource{
					Bytes: block.Source.Data,
				},
			},
		}, nil

	case "tool_use":
		return &BedrockContentBlock{
			ToolUse: &BedrockToolUse{
				ToolUseID: block.ID,
				Name:      block.Name,
				Input:     block.Input,
			},
		}, nil

	case "tool_result":
		result := &BedrockToolResult{
			ToolUseID: block.GetToolUseID(),
		}
		if block.IsError != nil && *block.IsError {
			result.Status = "error"
		}

		// tool_result content: check content field, then output field (OpenAI-style)
		if len(block.Content) > 0 {
			var contentStr string
			if err := json.Unmarshal(block.Content, &contentStr); err == nil {
				text := contentStr
				result.Content = []BedrockContentBlock{{Text: &text}}
			} else {
				var innerBlocks []AnthropicContentBlock
				if err := json.Unmarshal(block.Content, &innerBlocks); err != nil {
					return nil, fmt.Errorf("unmarshal tool_result content: %w", err)
				}
				for _, ib := range innerBlocks {
					converted, err := convertContentBlock(ib)
					if err != nil {
						return nil, err
					}
					result.Content = append(result.Content, *converted)
				}
			}
		} else if block.Output != "" {
			// OpenAI-style: output field instead of content
			text := block.Output
			result.Content = []BedrockContentBlock{{Text: &text}}
		}

		return &BedrockContentBlock{ToolResult: result}, nil

	default:
		return nil, fmt.Errorf("unsupported content block type: %q", blockType)
	}
}

func convertSystem(raw json.RawMessage) ([]BedrockSystemBlock, error) {
	// Try string first
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []BedrockSystemBlock{{Text: s}}, nil
	}

	// Try array of objects with text field
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, fmt.Errorf("unmarshal system: %w", err)
	}

	result := make([]BedrockSystemBlock, 0, len(blocks))
	for _, b := range blocks {
		result = append(result, BedrockSystemBlock{Text: b.Text})
	}
	return result, nil
}

func convertTools(tools []AnthropicTool) *BedrockToolConfig {
	config := &BedrockToolConfig{
		Tools: make([]BedrockToolDef, 0, len(tools)),
	}

	for _, t := range tools {
		// Wrap input_schema in {"json": ...} for Bedrock
		wrappedSchema, _ := json.Marshal(map[string]json.RawMessage{
			"json": t.InputSchema,
		})
		config.Tools = append(config.Tools, BedrockToolDef{
			ToolSpec: &BedrockToolSpec{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: wrappedSchema,
			},
		})
	}

	return config
}

func extractImageFormat(mediaType string) string {
	// "image/png" -> "png", "image/jpeg" -> "jpeg", etc.
	parts := strings.SplitN(mediaType, "/", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return "png"
}
