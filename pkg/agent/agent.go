// Package agent provides a wrapper around the ollama API to create an agent that can use tools.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/klaskosk/testo-resumado-agento/pkg/backend"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

var errChatDone = errors.New("chat done")

// Agent is a wrapper around LLM backends to create an agent that can use tools. It provides the [Run] method to start
// the agent and continue processing the conversation.
type Agent struct {
	backend      backend.Backend
	tools        []backend.Tool
	ollamaTools  []ollamaapi.Tool  // Keep original ollama tools for direct use
	toolHandlers map[string]tools.ToolHandler
	model        string
	workingDir   string
}

// NewAgentOption is a function that configures an Agent. It should only be implemented by the agent package.
type NewAgentOption func(*Agent)

// WithToolDefinitions sets the tool definitions for the agent.
func WithToolDefinitions(toolDefinitions []tools.ToolDefinition) NewAgentOption {
	return func(a *Agent) {
		a.tools = make([]backend.Tool, len(toolDefinitions))
		a.ollamaTools = make([]ollamaapi.Tool, len(toolDefinitions))
		a.toolHandlers = make(map[string]tools.ToolHandler, len(toolDefinitions))

		for i, tool := range toolDefinitions {
			// Store original ollama tools
			a.ollamaTools[i] = tool.OllamaTool
			
			// Convert to backend format with proper parameters
			params := make(map[string]interface{})
			params["type"] = tool.OllamaTool.Function.Parameters.Type
			params["required"] = tool.OllamaTool.Function.Parameters.Required
			
			// Convert properties
			if tool.OllamaTool.Function.Parameters.Properties != nil {
				props := make(map[string]interface{})
				for key, prop := range tool.OllamaTool.Function.Parameters.Properties {
					propMap := map[string]interface{}{
						"type": prop.Type,
						"description": prop.Description,
					}
					props[key] = propMap
				}
				params["properties"] = props
			}
			
			a.tools[i] = backend.Tool{
				Type: tool.OllamaTool.Type,
				Function: backend.ToolFunction{
					Name:        tool.OllamaTool.Function.Name,
					Description: tool.OllamaTool.Function.Description,
					Parameters:  params,
				},
			}
			a.toolHandlers[tool.OllamaTool.Function.Name] = tool.Handler
		}
	}
}

// WithModel sets the model for the agent.
func WithModel(model string) NewAgentOption {
	return func(a *Agent) {
		a.model = model
	}
}

// WithWorkingDir sets the working directory for the agent.
func WithWorkingDir(workingDir string) NewAgentOption {
	return func(a *Agent) {
		a.workingDir = workingDir
	}
}

// NewAgent creates a new agent with the given backend and optional configuration.
// The only required argument is backend; all other configuration can be provided via options.
func NewAgent(backendInstance backend.Backend, opts ...NewAgentOption) *Agent {
	a := &Agent{
		backend:      backendInstance,
		tools:        make([]backend.Tool, 0),
		ollamaTools:  make([]ollamaapi.Tool, 0),
		toolHandlers: make(map[string]tools.ToolHandler),
		model:        "",
		workingDir:   ".",
	}

	for _, opt := range opts {
		opt(a)
	}

	return a
}

// Run starts the agent and continues processing the conversation. It does not stop until the agent is done calling
// tools.
func (a *Agent) Run(ctx context.Context, prompt string) error {
	klog.InfoS("Running agent", "prompt", prompt, "model", a.model, "workingDir", a.workingDir, "backend", a.backend.Name())

	messages := []backend.Message{
		{
			Role: "system",
			Content: "You are a helpful assistant that eagerly uses tools to help the user." +
				" You should continue using tools until the user's request is completed." +
				" You are currently in the directory " + a.workingDir + ".",
		},
		{
			Role:    "user",
			Content: prompt,
		},
	}

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context done: %w", ctx.Err())
		default:
			var err error

			messages, err = a.doChatStep(ctx, messages)
			if err != nil {
				if errors.Is(err, errChatDone) {
					klog.Info("Chat done")

					return nil
				}

				return fmt.Errorf("failed to chat: %w", err)
			}
		}
	}
}

func (a *Agent) doChatStep(
	ctx context.Context,
	messages []backend.Message,
) ([]backend.Message, error) {
	//nolint:errchkjson
	marshaledMessages, _ := json.MarshalIndent(messages, "", "    ")

	klog.InfoS(
		"Chatting with model",
		"model", a.model,
		"backend", a.backend.Name(),
		"messages", string(marshaledMessages),
	)

	var chatResponse *backend.ChatResponse
	var err error

	// Use specialized method for Ollama to avoid tool conversion issues
	if ollamaBackend, ok := a.backend.(*backend.OllamaBackend); ok {
		// Convert messages to Ollama format
		ollamaMessages := make([]ollamaapi.Message, len(messages))
		for i, msg := range messages {
			ollamaMessages[i] = ollamaapi.Message{
				Role:       msg.Role,
				Content:    msg.Content,
				Thinking:   msg.Thinking,
				ToolCallID: msg.ToolCallID,
			}
			// Convert tool calls if present
			if len(msg.ToolCalls) > 0 {
				ollamaMessages[i].ToolCalls = make([]ollamaapi.ToolCall, len(msg.ToolCalls))
				for j, tc := range msg.ToolCalls {
					ollamaMessages[i].ToolCalls[j] = ollamaapi.ToolCall{
						ID: tc.ID,
						Function: ollamaapi.ToolCallFunction{
							Name:      tc.Function.Name,
							Arguments: tc.Function.Arguments,
						},
					}
				}
			}
		}
		chatResponse, err = ollamaBackend.ChatWithOllamaTools(ctx, a.model, ollamaMessages, a.ollamaTools)
	} else {
		// Use generic backend interface
		chatResponse, err = a.backend.Chat(ctx, &backend.ChatRequest{
			Model:    a.model,
			Messages: messages,
			Tools:    a.tools,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("failed to chat: %w", err)
	}

	logChatResponse(chatResponse)

	messages = append(messages, chatResponse.Message)

	if chatResponse.Message.Thinking != "" {
		//nolint:forbidigo // useful for testing
		fmt.Println("thinking> " + chatResponse.Message.Thinking)
	}

	if chatResponse.Message.Content != "" {
		//nolint:forbidigo // useful for testing
		fmt.Println("response> " + chatResponse.Message.Content)
	}

	if len(chatResponse.Message.ToolCalls) == 0 && chatResponse.Message.Content != "" {
		return messages, errChatDone
	}

	for _, toolCall := range chatResponse.Message.ToolCalls {
		toolResult := a.callTool(ctx, toolCall.Function.Name, toolCall.Function.Arguments)
		toolResult.ToolCallID = toolCall.ID
		messages = append(messages, toolResult)
	}

	return messages, nil
}

// callTool calls the given tool with the given arguments.
func (a *Agent) callTool(
	ctx context.Context,
	toolName string,
	args map[string]any,
) backend.Message {
	toolHandler, ok := a.toolHandlers[toolName]
	if !ok {
		return backend.Message{
			Role:    "tool",
			Content: fmt.Sprintf("<error>Tool %q not found</error>", toolName),
		}
	}

	// Call the tool handler and convert the result to backend.Message
	result := toolHandler(ctx, args)
	return backend.Message{
		Role:       result.Role,
		Content:    result.Content,
		ToolCallID: result.ToolCallID,
	}
}

// logChatResponse logs the chat response to the console.
func logChatResponse(response *backend.ChatResponse) {
	//nolint:errchkjson
	marshaled, _ := json.MarshalIndent(response, "", "    ")

	klog.InfoS("Received model response", "response", string(marshaled))
}
