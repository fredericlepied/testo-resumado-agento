// Package main is the main package for the resumu binary.
package main

import (
	"context"
	"os"

	"github.com/klaskosk/testo-resumado-agento/pkg/agent"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools"
	ollamaapi "github.com/ollama/ollama/api"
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

	// Ensure the document directory exists
	err = os.MkdirAll(cfg.DocumentDirectory, 0o750)
	if err != nil {
		klog.Fatalf("Failed to create document directory: %v", err)
	}

	httpClient := cfg.GetHTTPClient()
	client := ollamaapi.NewClient(cfg.OllamaURL, httpClient)

	agentInstance := agent.NewAgent(
		client,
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
