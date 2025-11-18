package tools

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/consts"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/utils"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

// ToolSearchFiles is a tool that searches for files matching a glob pattern.
var ToolSearchFiles = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name:        "search_files",
			Description: "Search for files matching a glob pattern with ** support (e.g., '*.go', '**/*.ts', 'src/**/*.js').",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"pattern": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The glob pattern to match files (e.g., '*.go', '**/*.ts', 'src/**/*.js')." +
							" Supports ** for recursive directory matching. Relative to the current working directory.",
					},
					"limit": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The maximum number of results to return. Defaults to %d",
							consts.DefaultLimit,
						),
					},
					"offset": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The offset to start returning results from. Defaults to %d",
							consts.DefaultOffset,
						),
					},
				},
				Required: []string{"pattern"},
			},
		},
	},
	Handler: callSearchFiles,
}

type searchFilesArgs struct {
	Pattern string `mapstructure:"pattern"`
	Limit   uint64 `mapstructure:"limit"`
	Offset  uint64 `mapstructure:"offset"`
}

func (a searchFilesArgs) String() string {
	return fmt.Sprintf("pattern=%q limit=%d offset=%d", a.Pattern, a.Limit, a.Offset)
}

func getDefaultSearchFilesArgs() searchFilesArgs {
	return searchFilesArgs{
		Pattern: "",
		Limit:   consts.DefaultLimit,
		Offset:  consts.DefaultOffset,
	}
}

func callSearchFiles(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultSearchFilesArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.Pattern == "" {
		return utils.CreateMessageFromError(errors.New("pattern is required"))
	}

	structuredArgs.Pattern = strings.TrimPrefix(structuredArgs.Pattern, "./")

	// Get the working directory from the context config
	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	klog.InfoS(
		"Searching files with glob",
		"args",
		structuredArgs.String(),
		"workingDir",
		cfg.WorkingDirectory,
	)

	results, err := searchFiles(ctx, cfg.WorkingDirectory, structuredArgs.Pattern)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	totalResults := uint64(len(results))
	if structuredArgs.Offset >= totalResults {
		return utils.CreateMessageFromContentWithParameters(
			"search_results",
			"",
			map[string]any{
				"count": 0,
				"total": totalResults,
			},
		)
	}

	start := structuredArgs.Offset
	end := min(structuredArgs.Offset+structuredArgs.Limit, totalResults)

	filteredResults := results[start:end]
	content := strings.Join(filteredResults, "\n")

	return utils.CreateMessageFromContentWithParameters(
		"search_results",
		content,
		map[string]any{
			"count": len(filteredResults),
			"total": totalResults,
		},
	)
}

// searchFiles searches for files matching the given glob pattern using the find command. This implementation supports
// ** for recursive directory matching via find's -wholename option.
func searchFiles(ctx context.Context, workingDir, pattern string) ([]string, error) {
	// Convert the pattern to work with find's -wholename option. The pattern should start with ./ for find to work
	// correctly.
	if !strings.HasPrefix(pattern, "./") && !strings.HasPrefix(pattern, "/") {
		pattern = "./" + pattern
	}

	// Use find with -wholename to support ** patterns
	// find . -wholename "pattern" -type f
	args := []string{
		".",
		"-wholename", pattern,
		"-type", "f",
	}

	//nolint:gosec // use the agent at your own risk
	cmd := exec.CommandContext(ctx, "find", args...)
	cmd.Dir = workingDir

	klog.InfoS(
		"Running find command",
		"command", "find",
		"args", args,
		"workingDir", workingDir,
	)

	output, err := cmd.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			// Exit code 1 means no matches found, which is not an error
			if exitError.ExitCode() == 1 {
				return []string{}, nil
			}
		}

		return nil, fmt.Errorf("failed to run find: %w", err)
	}

	// Parse the output
	outputStr := strings.TrimSuffix(string(output), "\n")
	if outputStr == "" {
		return []string{}, nil
	}

	lines := strings.Split(outputStr, "\n")
	files := make([]string, 0, len(lines))

	for _, line := range lines {
		if line == "" {
			continue
		}

		normalizedPath := filepath.ToSlash(line)
		files = append(files, normalizedPath)
	}

	return files, nil
}
