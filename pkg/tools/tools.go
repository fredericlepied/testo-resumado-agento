// Package tools provides tools for the agent. It includes both the types for tools and the definitions of the tools.
package tools

import (
	"context"

	ollamaapi "github.com/ollama/ollama/api"
)

// ToolHandler is a function that handles a tool call.
type ToolHandler func(ctx context.Context, args map[string]any) ollamaapi.Message

// ToolDefinition is a definition of a tool. It includes the Ollama tool definition and the function that handles the
// tool call. The Ollama tool definition is sent to the Ollama API and the function is called when the tool is used.
type ToolDefinition struct {
	OllamaTool ollamaapi.Tool
	Handler    ToolHandler
}

// AllToolDefinitions is a list of all tool definitions in this package.
var AllToolDefinitions = []ToolDefinition{
	ToolListDir,
	ToolReadFile,
	ToolGrep,
	ToolSearchFiles,
	// Deprecating in favor of save_document
	// ToolWriteFile,
	ToolSaveDocument,
}
