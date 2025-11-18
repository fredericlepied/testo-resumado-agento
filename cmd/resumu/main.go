// Package main is the main package for the resumu binary.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/klaskosk/testo-resumado-agento/pkg/agent"
	"github.com/klaskosk/testo-resumado-agento/pkg/backend"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools"
	ollamaapi "github.com/ollama/ollama/api"
	"github.com/sashabaranov/go-openai"
	"k8s.io/klog/v2"
)

func main() {
	klog.InitFlags(nil)
	defer klog.Flush()

	cfg, err := config.Load()
	if err != nil {
		klog.Fatalf("Failed to load configuration: %v", err)
	}

	klog.InfoS("Configuration loaded", "config", cfg.String())

	// Handle --list-models flag
	if cfg.Backend == "openai" && cfg.HasListModelsFlag() {
		models, err := config.ListAvailableModels(cfg.OpenAIURL, cfg.GetHTTPClient())
		if err != nil {
			klog.Fatalf("Failed to list models: %v", err)
		}
		
		fmt.Println("Available models:")
		for _, model := range models {
			fmt.Printf("  %s\n", model)
		}
		return
	}

	// Ensure the document directory exists
	err = os.MkdirAll(cfg.DocumentDirectory, 0o750)
	if err != nil {
		klog.Fatalf("Failed to create document directory: %v", err)
	}

	// Create backend based on configuration
	var backendInstance backend.Backend
	switch cfg.Backend {
	case "ollama":
		httpClient := cfg.GetHTTPClient()
		ollamaClient := ollamaapi.NewClient(cfg.OllamaURL, httpClient)
		backendInstance = backend.NewOllamaBackend(ollamaClient)
	case "openai":
		openaiConfig := openai.DefaultConfig(cfg.OpenAIAPIKey)
		openaiConfig.BaseURL = cfg.OpenAIURL
		openaiClient := openai.NewClientWithConfig(openaiConfig)
		backendInstance = backend.NewOpenAIBackend(openaiClient)
	default:
		klog.Fatalf("Unknown backend: %s. Supported backends: ollama, openai", cfg.Backend)
	}

	agentInstance := agent.NewAgent(
		backendInstance,
		agent.WithToolDefinitions(tools.AllToolDefinitions),
		agent.WithModel(cfg.Model),
		agent.WithWorkingDir(cfg.WorkingDirectory),
	)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	// Attach config to context so tools can access it
	ctx = config.WithConfig(ctx, cfg)

	err = agentInstance.Run(ctx, cfg.Prompt)
	if err != nil {
		klog.Fatalf("Failed to run agent: %v", err)
	}

	klog.Info("Agent finished")
}
