package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

// OpenAIBackend implements the Backend interface using OpenAI-compatible APIs
type OpenAIBackend struct {
	client *openai.Client
}

// NewOpenAIBackend creates a new OpenAI-compatible backend
func NewOpenAIBackend(client *openai.Client) *OpenAIBackend {
	return &OpenAIBackend{
		client: client,
	}
}

// Name returns the name of the backend
func (o *OpenAIBackend) Name() string {
	return "openai"
}

// Chat implements the Backend interface
func (o *OpenAIBackend) Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error) {
	// Create a child context with timeout for the HTTP request
	// Use 120 seconds for HTTP timeout to handle slow llama.cpp processing
	httpTimeout := 120 * time.Second
	httpCtx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()
	
	// Check if the original context has a shorter deadline
	if deadline, ok := ctx.Deadline(); ok {
		if time.Until(deadline) < httpTimeout {
			httpCtx = ctx
		}
	}
	// Convert our generic message format to OpenAI's format
	openaiMessages := make([]openai.ChatCompletionMessage, len(request.Messages))
	for i, msg := range request.Messages {
		openaiMsg := openai.ChatCompletionMessage{
			Role:    msg.Role,
			Content: msg.Content,
		}

		// Convert tool calls
		if len(msg.ToolCalls) > 0 {
			openaiMsg.ToolCalls = make([]openai.ToolCall, len(msg.ToolCalls))
			for j, tc := range msg.ToolCalls {
				// Convert arguments map to JSON string
				argsStr, err := convertMapToJSONString(tc.Function.Arguments)
				if err != nil {
					return nil, fmt.Errorf("failed to convert tool call arguments: %w", err)
				}
				
				openaiMsg.ToolCalls[j] = openai.ToolCall{
					ID:   tc.ID,
					Type: openai.ToolTypeFunction,
					Function: openai.FunctionCall{
						Name:      tc.Function.Name,
						Arguments: argsStr,
					},
				}
			}
		}

		if msg.ToolCallID != "" {
			openaiMsg.ToolCallID = msg.ToolCallID
		}

		openaiMessages[i] = openaiMsg
	}

	// Convert tools
	var openaiTools []openai.Tool
	if len(request.Tools) > 0 {
		openaiTools = make([]openai.Tool, len(request.Tools))
		for i, tool := range request.Tools {
			openaiTools[i] = openai.Tool{
				Type: openai.ToolTypeFunction,
				Function: &openai.FunctionDefinition{
					Name:        tool.Function.Name,
					Description: tool.Function.Description,
					Parameters:  tool.Function.Parameters,
				},
			}
		}
	}

	// Retry logic for llama.cpp stability
	var resp openai.ChatCompletionResponse
	var err error
	
	maxRetries := 2
	for attempt := 0; attempt <= maxRetries; attempt++ {
		chatRequest := openai.ChatCompletionRequest{
			Model:       request.Model,
			Messages:    openaiMessages,
			Stream:      false,        // Required for llama.cpp
			Temperature: 0.7,         // Required for llama.cpp
			MaxTokens:   1024,        // Reduced for better performance
		}
		
		// Only add tools if there are any to avoid extra complexity
		if len(openaiTools) > 0 {
			chatRequest.Tools = openaiTools
		}
		
		resp, err = o.client.CreateChatCompletion(httpCtx, chatRequest)
		
		if err == nil {
			break // Success
		}
		
		// Only retry on timeout or connection errors
		if attempt < maxRetries && isRetryableError(err) {
			fmt.Printf("Attempt %d failed, retrying in 2 seconds: %v\n", attempt+1, err)
			time.Sleep(2 * time.Second)
			continue
		}
		
		break // Don't retry non-retryable errors or if max retries exceeded
	}

	if err != nil {
		return nil, fmt.Errorf("openai chat completion failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no choices returned from OpenAI")
	}

	choice := resp.Choices[0]

	// Convert response back to our generic format
	responseMsg := Message{
		Role:    choice.Message.Role,
		Content: choice.Message.Content,
	}

	// Convert tool calls from response
	if len(choice.Message.ToolCalls) > 0 {
		responseMsg.ToolCalls = make([]ToolCall, len(choice.Message.ToolCalls))
		for i, tc := range choice.Message.ToolCalls {
			// Convert JSON string back to map
			args, err := convertJSONStringToMap(tc.Function.Arguments)
			if err != nil {
				return nil, fmt.Errorf("failed to parse tool call arguments: %w", err)
			}

			responseMsg.ToolCalls[i] = ToolCall{
				ID:   tc.ID,
				Type: string(tc.Type),
				Function: Function{
					Name:      tc.Function.Name,
					Arguments: args,
				},
			}
		}
	}

	return &ChatResponse{
		Message: responseMsg,
	}, nil
}

// Helper function to convert map to JSON string
func convertMapToJSONString(m map[string]interface{}) (string, error) {
	if m == nil {
		return "{}", nil
	}
	
	// For simplicity, we'll use a basic approach
	// In practice, you might want to use json.Marshal
	result := "{"
	first := true
	for k, v := range m {
		if !first {
			result += ","
		}
		result += fmt.Sprintf(`"%s":`, k)
		switch val := v.(type) {
		case string:
			result += fmt.Sprintf(`"%s"`, val)
		case int, int64, float64:
			result += fmt.Sprintf("%v", val)
		case bool:
			result += fmt.Sprintf("%v", val)
		default:
			result += fmt.Sprintf(`"%v"`, val)
		}
		first = false
	}
	result += "}"
	return result, nil
}

// isRetryableError determines if an error is worth retrying
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	
	errStr := err.Error()
	
	// Network timeout errors
	if strings.Contains(errStr, "context deadline exceeded") {
		return true
	}
	
	// Connection errors
	if strings.Contains(errStr, "connection refused") || 
	   strings.Contains(errStr, "connection reset") ||
	   strings.Contains(errStr, "no such host") {
		return true
	}
	
	// Network errors
	if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		return true
	}
	
	return false
}

// Helper function to convert JSON string to map
func convertJSONStringToMap(jsonStr string) (map[string]interface{}, error) {
	if jsonStr == "" {
		return make(map[string]interface{}), nil
	}
	
	var result map[string]interface{}
	err := json.Unmarshal([]byte(jsonStr), &result)
	if err != nil {
		return nil, fmt.Errorf("failed to parse JSON string: %w", err)
	}
	
	return result, nil
}