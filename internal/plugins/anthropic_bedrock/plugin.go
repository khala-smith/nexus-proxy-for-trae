package anthropic_bedrock

import (
	"net/http"

	"nexus-proxy-for-trae/internal/config"
	"nexus-proxy-for-trae/internal/plugin"
)

// AnthropicBedrockPlugin handles conversion between Anthropic Messages API
// and AWS Bedrock Converse API via Nexus.
type AnthropicBedrockPlugin struct {
	conv           *converter
	streamConv     *streamConverter
}

// New creates a new AnthropicBedrockPlugin with the given config.
func New(cfg *config.NexusConfig) *AnthropicBedrockPlugin {
	c := &converter{cfg: cfg}
	return &AnthropicBedrockPlugin{
		conv:       c,
		streamConv: &streamConverter{conv: c},
	}
}

func (p *AnthropicBedrockPlugin) Name() string {
	return "anthropic-bedrock"
}

func (p *AnthropicBedrockPlugin) Match(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == "/v1/messages"
}

func (p *AnthropicBedrockPlugin) Converter() plugin.RequestConverter {
	return p.conv
}

func (p *AnthropicBedrockPlugin) StreamConverter() plugin.StreamingConverter {
	return p.streamConv
}
