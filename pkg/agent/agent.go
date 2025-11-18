// Package agent provides a wrapper around the ollama API to create an agent that can use tools.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/klaskosk/testo-resumado-agento/pkg/tools"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
)

var errChatDone = errors.New("chat done")

// Agent is a wrapper around the ollama API to create an agent that can use tools. It provides the [Run] method to start
// the agent and continue processing the conversation.
type Agent struct {
	client       *ollamaapi.Client
	ollamaTools  []ollamaapi.Tool
	toolHandlers map[string]tools.ToolHandler
	model        string
	workingDir   string
}

// NewAgentOption is a function that configures an Agent. It should only be implemented by the agent package.
type NewAgentOption func(*Agent)

// WithToolDefinitions sets the tool definitions for the agent.
func WithToolDefinitions(toolDefinitions []tools.ToolDefinition) NewAgentOption {
	return func(a *Agent) {
		a.ollamaTools = make([]ollamaapi.Tool, len(toolDefinitions))
		a.toolHandlers = make(map[string]tools.ToolHandler, len(toolDefinitions))

		for i, tool := range toolDefinitions {
			a.ollamaTools[i] = tool.OllamaTool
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

// NewAgent creates a new agent with the given client and optional configuration.
// The only required argument is client; all other configuration can be provided via options.
func NewAgent(client *ollamaapi.Client, opts ...NewAgentOption) *Agent {
	a := &Agent{
		client:       client,
		ollamaTools:  []ollamaapi.Tool{},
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
	klog.InfoS("Running agent", "prompt", prompt, "model", a.model, "workingDir", a.workingDir)

	messages := []ollamaapi.Message{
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
	messages []ollamaapi.Message,
) ([]ollamaapi.Message, error) {
	var chatResponse ollamaapi.ChatResponse

	//nolint:errchkjson
	marshaledMessages, _ := json.MarshalIndent(messages, "", "    ")

	klog.InfoS(
		"Chatting with model",
		"model", a.model,
		"messages", string(marshaledMessages),
	)

	err := a.client.Chat(ctx, &ollamaapi.ChatRequest{
		Model:    a.model,
		Messages: messages,
		Tools:    a.ollamaTools,
		Stream:   ptr.To(false),
	}, func(response ollamaapi.ChatResponse) error {
		chatResponse = response

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to chat: %w", err)
	}

	logChatResponse(&chatResponse)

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
) ollamaapi.Message {
	toolHandler, ok := a.toolHandlers[toolName]
	if !ok {
		return ollamaapi.Message{
			Role:    "tool",
			Content: fmt.Sprintf("<error>Tool %q not found</error>", toolName),
		}
	}

	return toolHandler(ctx, args)
}

// logChatResponse logs the chat response to the console.
func logChatResponse(response *ollamaapi.ChatResponse) {
	//nolint:errchkjson
	marshaled, _ := json.MarshalIndent(response, "", "    ")

	klog.InfoS("Received model response", "response", string(marshaled))
}
