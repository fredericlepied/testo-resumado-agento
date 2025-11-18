package tools

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/go-viper/mapstructure/v2"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/consts"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/utils"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

// ToolWriteFile is a tool that writes text to a file.
var ToolWriteFile = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name:        "write_file",
			Description: "Write text to a file. The file will be created if it doesn't exist, or truncated if it does.",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"path": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The path to the file to write to, relative to the current working directory.",
					},
					"content": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The content to write to the file.",
					},
				},
				Required: []string{"path", "content"},
			},
		},
	},
	Handler: callWriteFile,
}

type writeFileArgs struct {
	Path    string `mapstructure:"path"`
	Content string `mapstructure:"content"`
}

func (a writeFileArgs) String() string {
	return fmt.Sprintf("path=%q contentLength=%d", a.Path, len(a.Content))
}

func getDefaultWriteFileArgs() writeFileArgs {
	return writeFileArgs{
		Path:    "",
		Content: "",
	}
}

func callWriteFile(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultWriteFileArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.Path == "" {
		return utils.CreateMessageFromError(errors.New("path is required"))
	}

	// Get the working directory from the context config
	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	// Ensure the path is relative to the working directory
	relativePath, err := utils.EnsureRelativePath(structuredArgs.Path, cfg.WorkingDirectory)
	if err != nil {
		return utils.CreateMessageFromError(
			fmt.Errorf("failed to ensure relative path: %w", err),
		)
	}

	klog.InfoS(
		"Writing file",
		"args",
		writeFileArgs{
			Path:    relativePath,
			Content: structuredArgs.Content,
		}.String(),
	)

	err = writeFile(cfg.WorkingDirectory, relativePath, structuredArgs.Content)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	return utils.CreateMessageFromContent("File written successfully.")
}

// writeFile writes the given content to the specified file path.
// It uses os.OpenRoot to restrict file operations to the working directory.
func writeFile(workingDir, path, content string) error {
	root, err := os.OpenRoot(workingDir)
	if err != nil {
		return fmt.Errorf("failed to open root directory: %w", err)
	}

	defer func() {
		closeErr := root.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"Failed to close root",
				"path",
				path,
				"error",
				closeErr,
			)
		}
	}()

	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}

	defer func() {
		closeErr := file.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"Failed to close file",
				"path",
				path,
				"error",
				closeErr,
			)
		}
	}()

	_, err = file.WriteString(content)
	if err != nil {
		return fmt.Errorf("failed to write to file: %w", err)
	}

	return nil
}
