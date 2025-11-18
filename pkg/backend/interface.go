// Package backend provides an abstraction for different LLM backends (Ollama, OpenAI-compatible, etc.)
package backend

import (
	"context"
)

// Message represents a chat message that can be sent to any backend
type Message struct {
	Role     string            `json:"role"`
	Content  string            `json:"content"`
	ToolCalls []ToolCall       `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Thinking string            `json:"thinking,omitempty"`
}

// ToolCall represents a tool call from the assistant
type ToolCall struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

// Function represents the function details in a tool call
type Function struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// Tool represents a tool definition that can be used by the backend
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction represents the function definition for a tool
type ToolFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// ChatRequest represents a request to the backend for a chat completion
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []Tool    `json:"tools,omitempty"`
}

// ChatResponse represents the response from a backend chat completion
type ChatResponse struct {
	Message Message `json:"message"`
}

// Backend defines the interface that all LLM backends must implement
type Backend interface {
	// Chat sends a chat request to the backend and returns the response
	Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error)
	
	// Name returns the name of the backend (e.g., "ollama", "openai")
	Name() string
}