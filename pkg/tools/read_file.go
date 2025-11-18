package tools

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/consts"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/utils"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

// ToolReadFile is a tool that reads a file and returns the contents.
var ToolReadFile = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name: "read_file",
			Description: "Read lines from a file and return sections of the content." +
				" The offset and limit parameters are used to return a specific section of the file.",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"path": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The path to the file to read, relative to the current working directory.",
					},
					"limit": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The number of lines to read. Defaults to %d",
							consts.DefaultLimit,
						),
					},
					"offset": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The offset to start reading from. Defaults to %d",
							consts.DefaultOffset,
						),
					},
				},
				Required: []string{"path"},
			},
		},
	},
	Handler: callReadFile,
}

type readFileArgs struct {
	Path   string `mapstructure:"path"`
	Limit  uint64 `mapstructure:"limit"`
	Offset uint64 `mapstructure:"offset"`
}

func (a readFileArgs) String() string {
	return fmt.Sprintf("path=%q limit=%d offset=%d", a.Path, a.Limit, a.Offset)
}

func getDefaultReadFileArgs() readFileArgs {
	return readFileArgs{
		Path:   "",
		Limit:  consts.DefaultLimit,
		Offset: consts.DefaultOffset,
	}
}

func callReadFile(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultReadFileArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.Path == "" {
		return utils.CreateMessageFromError(errors.New("path is required"))
	}

	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	relPath, err := utils.EnsureRelativePath(structuredArgs.Path, cfg.WorkingDirectory)
	if err != nil {
		return utils.CreateMessageFromError(
			fmt.Errorf("failed to ensure relative path: %w", err),
		)
	}

	klog.InfoS(
		"Reading file",
		"args",
		readFileArgs{
			Path:   relPath,
			Limit:  structuredArgs.Limit,
			Offset: structuredArgs.Offset,
		}.String(),
		"workingDir",
		cfg.WorkingDirectory,
	)

	lines, err := readFile(
		cfg.WorkingDirectory,
		relPath,
		structuredArgs.Offset,
		structuredArgs.Limit,
	)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	content := strings.Join(lines, "\n")

	return utils.CreateMessageFromContentWithParameters(
		"file_contents",
		content,
		map[string]any{
			"count": len(lines),
		},
	)
}

// readFile reads the given file by using os.OpenInRoot. This prevents opening files outside of the root directory.
func readFile(root, path string, offset, limit uint64) ([]string, error) {
	file, err := os.OpenInRoot(root, path)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	defer func() {
		closeErr := file.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"Failed to close file",
				"root",
				root,
				"path",
				path,
				"error",
				closeErr,
			)
		}
	}()

	scanner := bufio.NewScanner(file)

	lines := make([]string, 0, limit)

	for range offset {
		if !scanner.Scan() {
			if scanner.Err() != nil {
				return nil, fmt.Errorf("failed to read file: %w", scanner.Err())
			}

			return nil, errors.New("reached end of file before offset")
		}
	}

	for range limit {
		if !scanner.Scan() {
			break
		}

		lines = append(lines, scanner.Text())
	}

	err = scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return lines, nil
}
