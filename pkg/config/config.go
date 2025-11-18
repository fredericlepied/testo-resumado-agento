// Package config provides configuration for the application. It supports loading configuration from command-line flags.
package config

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// Config holds all configuration for the application.
type Config struct {
	// WorkingDirectory is the directory where the agent will operate. It will always be an absolute path.
	WorkingDirectory string
	// DocumentDirectory is the directory where documents will be saved. It will always be an absolute path.
	DocumentDirectory string
	// Model is the model to use. For Ollama, use model names like "granite4:3b-h". For OpenAI-compatible, use model names like "deepseek-coder-33b-instruct".
	Model string
	// Prompt is the initial prompt to send to the agent.
	Prompt string
	// Timeout is the maximum duration the agent will run before being cancelled.
	Timeout time.Duration
	// Backend specifies which backend to use: "ollama" or "openai"
	Backend string
	// OllamaURL is the URL of the Ollama server (used when Backend is "ollama").
	OllamaURL *url.URL
	// OpenAIURL is the base URL for OpenAI-compatible API (used when Backend is "openai").
	OpenAIURL string
	// OpenAIAPIKey is the API key for OpenAI-compatible API (usually not needed for local llama.cpp).
	OpenAIAPIKey string
	// InsecureSkipVerify disables TLS certificate verification.
	InsecureSkipVerify bool
}

// setupFlags defines command-line flags, parses them, binds them to viper, and sets defaults.
func setupFlags() error {
	pflag.StringP(
		"working-directory",
		"d",
		"",
		"Working directory for the agent (defaults to current directory)",
	)
	pflag.String(
		"document-directory",
		"./documents",
		"Directory where documents will be saved (defaults to ./documents)",
	)
	pflag.StringP("model", "m", "granite4:3b-h", "Model to use (depends on backend)")
	pflag.StringP("prompt", "p", "", "Initial prompt to send to the agent")
	pflag.DurationP(
		"timeout",
		"t",
		5*time.Minute,
		"Maximum duration the agent will run before being cancelled",
	)
	pflag.StringP(
		"backend",
		"b",
		"ollama",
		"Backend to use: 'ollama' or 'openai'",
	)
	pflag.String(
		"ollama-host",
		"http://localhost:11434",
		"Ollama server URL (used when backend is 'ollama')",
	)
	pflag.String(
		"openai-url",
		"http://localhost:8080/v1",
		"OpenAI-compatible API base URL (used when backend is 'openai')",
	)
	pflag.String(
		"openai-api-key",
		"",
		"OpenAI API key (usually not needed for local servers)",
	)
	pflag.BoolP(
		"insecure-skip-verify",
		"k",
		false,
		"Disable TLS certificate verification",
	)
	pflag.Bool(
		"list-models",
		false,
		"List available models and exit (only works with OpenAI backend)",
	)

	pflag.Parse()

	err := viper.BindPFlags(pflag.CommandLine)
	if err != nil {
		return fmt.Errorf("failed to bind flags: %w", err)
	}

	viper.SetDefault("document-directory", "./documents")
	viper.SetDefault("model", "granite4:3b-h")
	viper.SetDefault("timeout", 5*time.Minute)
	viper.SetDefault("backend", "ollama")
	viper.SetDefault("ollama-host", "http://localhost:11434")
	viper.SetDefault("openai-url", "http://localhost:8080/v1")
	viper.SetDefault("openai-api-key", "")
	viper.SetDefault("insecure-skip-verify", false)
	viper.SetDefault("list-models", false)

	return nil
}

// getWorkingDirectory resolves the working directory to an absolute path.
func getWorkingDirectory() (string, error) {
	workingDir := viper.GetString("working-directory")
	if workingDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("failed to get current working directory: %w", err)
		}

		return cwd, nil
	}

	absPath, err := filepath.Abs(workingDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve absolute path for working directory: %w", err)
	}

	return absPath, nil
}

// parseOllamaURL parses the Ollama host URL from configuration.
func parseOllamaURL() (*url.URL, error) {
	ollamaHost := viper.GetString("ollama-host")

	ollamaURL, err := url.Parse(ollamaHost)
	if err != nil {
		return nil, fmt.Errorf("invalid ollama-host URL: %w", err)
	}

	return ollamaURL, nil
}

// Load initializes and loads the configuration from command-line flags.
func Load() (*Config, error) {
	err := setupFlags()
	if err != nil {
		return nil, fmt.Errorf("failed to setup flags: %w", err)
	}

	workingDir, err := getWorkingDirectory()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}

	prompt := viper.GetString("prompt")
	// Skip prompt validation if we're just listing models
	if prompt == "" && !viper.GetBool("list-models") {
		return nil, errors.New("prompt is required (use --prompt or -p flag)")
	}

	ollamaURL, err := parseOllamaURL()
	if err != nil {
		return nil, fmt.Errorf("failed to parse Ollama URL: %w", err)
	}

	cfg := &Config{
		WorkingDirectory:   workingDir,
		DocumentDirectory:  viper.GetString("document-directory"),
		Model:              viper.GetString("model"),
		Prompt:             prompt,
		Timeout:            viper.GetDuration("timeout"),
		Backend:            viper.GetString("backend"),
		OllamaURL:          ollamaURL,
		OpenAIURL:          viper.GetString("openai-url"),
		OpenAIAPIKey:       viper.GetString("openai-api-key"),
		InsecureSkipVerify: viper.GetBool("insecure-skip-verify"),
	}

	// Resolve model name for OpenAI backend (supports substring matching)
	if cfg.Backend == "openai" {
		resolvedModel, err := ResolveModel(cfg.OpenAIURL, cfg.Model, cfg.GetHTTPClient())
		if err != nil {
			return nil, fmt.Errorf("failed to resolve model '%s': %w", cfg.Model, err)
		}
		cfg.Model = resolvedModel
	}

	return cfg, nil
}

// contextKey is a private type for context keys to avoid collisions.
type contextKey struct{}

// configKey is the context key for the Config.
var configKey = contextKey{}

// WithConfig returns a new context with the given Config attached.
func WithConfig(ctx context.Context, cfg *Config) context.Context {
	return context.WithValue(ctx, configKey, cfg)
}

// FromContext retrieves the Config from the context. If no Config is found, it returns nil.
func FromContext(ctx context.Context) *Config {
	cfg, ok := ctx.Value(configKey).(*Config)
	if !ok {
		return nil
	}

	return cfg
}

// String returns a string representation of the Config.
func (c *Config) String() string {
	return fmt.Sprintf(
		"backend=%q model=%q workingDirectory=%q documentDirectory=%q prompt=%q ollamaURL=%q openaiURL=%q timeout=%v insecureSkipVerify=%v",
		c.Backend,
		c.Model,
		c.WorkingDirectory,
		c.DocumentDirectory,
		c.Prompt,
		c.OllamaURL.String(),
		c.OpenAIURL,
		c.Timeout,
		c.InsecureSkipVerify,
	)
}

// HasListModelsFlag returns true if the --list-models flag was set
func (c *Config) HasListModelsFlag() bool {
	return viper.GetBool("list-models")
}

// GetHTTPClient returns an HTTP client configured based on the Config settings.
func (c *Config) GetHTTPClient() *http.Client {
	if c.InsecureSkipVerify {
		return &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					//nolint:gosec // use the option at your own risk
					InsecureSkipVerify: true,
				},
			},
		}
	}

	return http.DefaultClient
}
