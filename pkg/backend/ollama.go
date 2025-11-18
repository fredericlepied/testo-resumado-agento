package backend

import (
	"context"
	"fmt"

	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/utils/ptr"
)

// OllamaBackend implements the Backend interface using Ollama
type OllamaBackend struct {
	client *ollamaapi.Client
}

// NewOllamaBackend creates a new Ollama backend
func NewOllamaBackend(client *ollamaapi.Client) *OllamaBackend {
	return &OllamaBackend{
		client: client,
	}
}

// Name returns the name of the backend
func (o *OllamaBackend) Name() string {
	return "ollama"
}

// ChatWithOllamaTools is a special method for using original ollama tools directly
func (o *OllamaBackend) ChatWithOllamaTools(ctx context.Context, model string, messages []ollamaapi.Message, tools []ollamaapi.Tool) (*ChatResponse, error) {
	var chatResponse ollamaapi.ChatResponse
	err := o.client.Chat(ctx, &ollamaapi.ChatRequest{
		Model:    model,
		Messages: messages,
		Tools:    tools,
		Stream:   ptr.To(false),
	}, func(response ollamaapi.ChatResponse) error {
		chatResponse = response
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("ollama chat failed: %w", err)
	}

	// Convert response back to our generic format
	responseMsg := Message{
		Role:     chatResponse.Message.Role,
		Content:  chatResponse.Message.Content,
		Thinking: chatResponse.Message.Thinking,
	}

	// Convert tool calls from response
	if len(chatResponse.Message.ToolCalls) > 0 {
		responseMsg.ToolCalls = make([]ToolCall, len(chatResponse.Message.ToolCalls))
		for i, tc := range chatResponse.Message.ToolCalls {
			responseMsg.ToolCalls[i] = ToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: Function{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			}
		}
	}

	return &ChatResponse{
		Message: responseMsg,
	}, nil
}

// Chat implements the Backend interface
func (o *OllamaBackend) Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error) {
	// Convert our generic message format to Ollama's format
	ollamaMessages := make([]ollamaapi.Message, len(request.Messages))
	for i, msg := range request.Messages {
		ollamaMsg := ollamaapi.Message{
			Role:    msg.Role,
			Content: msg.Content,
			Thinking: msg.Thinking,
		}

		// Convert tool calls
		if len(msg.ToolCalls) > 0 {
			ollamaMsg.ToolCalls = make([]ollamaapi.ToolCall, len(msg.ToolCalls))
			for j, tc := range msg.ToolCalls {
				ollamaMsg.ToolCalls[j] = ollamaapi.ToolCall{
					ID: tc.ID,
					Function: ollamaapi.ToolCallFunction{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				}
			}
		}

		if msg.ToolCallID != "" {
			ollamaMsg.ToolCallID = msg.ToolCallID
		}

		ollamaMessages[i] = ollamaMsg
	}

	// Convert tools
	var ollamaTools []ollamaapi.Tool
	if len(request.Tools) > 0 {
		ollamaTools = make([]ollamaapi.Tool, len(request.Tools))
		for i, tool := range request.Tools {
			ollamaTools[i] = ollamaapi.Tool{
				Type: tool.Type,
				Function: ollamaapi.ToolFunction{
					Name:        tool.Function.Name,
					Description: tool.Function.Description,
					// For now, we'll handle parameters conversion more simply
					Parameters: ollamaapi.ToolFunctionParameters{
						Type:       "object",
						Properties: make(map[string]ollamaapi.ToolProperty),
					},
				},
			}
		}
	}

	var chatResponse ollamaapi.ChatResponse
	err := o.client.Chat(ctx, &ollamaapi.ChatRequest{
		Model:    request.Model,
		Messages: ollamaMessages,
		Tools:    ollamaTools,
		Stream:   ptr.To(false),
	}, func(response ollamaapi.ChatResponse) error {
		chatResponse = response
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("ollama chat failed: %w", err)
	}

	// Convert response back to our generic format
	responseMsg := Message{
		Role:     chatResponse.Message.Role,
		Content:  chatResponse.Message.Content,
		Thinking: chatResponse.Message.Thinking,
	}

	// Convert tool calls from response
	if len(chatResponse.Message.ToolCalls) > 0 {
		responseMsg.ToolCalls = make([]ToolCall, len(chatResponse.Message.ToolCalls))
		for i, tc := range chatResponse.Message.ToolCalls {
			responseMsg.ToolCalls[i] = ToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: Function{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			}
		}
	}

	return &ChatResponse{
		Message: responseMsg,
	}, nil
}