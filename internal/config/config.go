package config

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Nexus   NexusConfig   `yaml:"nexus"`
	Logging LoggingConfig `yaml:"logging"`
}

type ServerConfig struct {
	Listen       string        `yaml:"listen"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"`
}

type NexusConfig struct {
	BaseURL            string        `yaml:"base_url"`
	ConversePath       string        `yaml:"converse_path"`
	ConverseStreamPath string        `yaml:"converse_stream_path"`
	Timeout            time.Duration `yaml:"timeout"`
	TLSSkipVerify      bool          `yaml:"tls_skip_verify"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Server: ServerConfig{
			Listen:       ":8080",
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 300 * time.Second,
			IdleTimeout:  120 * time.Second,
		},
		Nexus: NexusConfig{
			BaseURL:            "https://genai-nexus.api.corpinter.net",
			ConversePath:       "/model/{model}/converse",
			ConverseStreamPath: "/model/{model}/converse-stream",
			Timeout:            60 * time.Second,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "json",
		},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
