// Package utils provides utility functions for the tools package. This is not intended to be used outside of the tools
// package.
package utils //nolint:revive // utils are specific to tools, not general purpose

import (
	"fmt"
	"path/filepath"
	"strings"

	ollamaapi "github.com/ollama/ollama/api"
)

// CreateMessageFromContent creates a tool message from content.
func CreateMessageFromContent(content string) ollamaapi.Message {
	return ollamaapi.Message{
		Role:    "tool",
		Content: content,
	}
}

// CreateMessageFromContentWithParameters creates a tool message from content with parameters. It outputs a pseudo-XML
// format like <tag key="value" ...>content</tag> with the parameters as attributes.
func CreateMessageFromContentWithParameters(
	tag string,
	content string,
	parameters map[string]any,
) ollamaapi.Message {
	var sb strings.Builder
	sb.WriteRune('<')
	sb.WriteString(tag)

	for key, value := range parameters {
		sb.WriteRune(' ')
		sb.WriteString(key)
		sb.WriteRune('=')
		sb.WriteRune('"')
		sb.WriteString(fmt.Sprintf("%v", value))
		sb.WriteRune('"')
	}

	sb.WriteRune('>')
	sb.WriteRune('\n')
	sb.WriteString(content)
	sb.WriteRune('\n')
	sb.WriteRune('<')
	sb.WriteRune('/')
	sb.WriteString(tag)
	sb.WriteRune('>')

	return ollamaapi.Message{
		Role:    "tool",
		Content: sb.String(),
	}
}

// CreateMessageFromError creates a tool message from an error.
func CreateMessageFromError(err error) ollamaapi.Message {
	return ollamaapi.Message{
		Role:    "tool",
		Content: "<error>" + err.Error() + "</error>",
	}
}

// EnsureRelativePath ensures that a path is relative to the working directory.
func EnsureRelativePath(path, workingDir string) (string, error) {
	if filepath.IsAbs(path) {
		var err error

		path, err = filepath.Rel(workingDir, path)
		if err != nil {
			return "", fmt.Errorf("failed to make path relative: %w", err)
		}
	}

	// The fs package does not support paths with a leading dot and slash, so we need to remove it.
	path = strings.TrimPrefix(path, "./")

	// Similarly, trailing slashes are not supported, so we need to remove them.
	path = strings.TrimSuffix(path, "/")

	return path, nil
}
