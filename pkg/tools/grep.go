package tools

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/consts"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/utils"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

// ToolGrep is a tool that searches for a pattern in files matching a glob pattern.
var ToolGrep = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name:        "grep",
			Description: "Search for a pattern in files matching a glob pattern using rg (ripgrep) or grep as fallback.",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"pattern": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The regex pattern to search for.",
					},
					"glob": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The glob pattern for files to search in (e.g., '*.go', '**/*.ts')." +
							" If not provided, searches all files in the current directory.",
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
	Handler: callGrep,
}

type grepArgs struct {
	Pattern string `mapstructure:"pattern"`
	Glob    string `mapstructure:"glob"`
	Limit   uint64 `mapstructure:"limit"`
	Offset  uint64 `mapstructure:"offset"`
}

func (a grepArgs) String() string {
	return fmt.Sprintf(
		"pattern=%q glob=%q limit=%d offset=%d", a.Pattern, a.Glob, a.Limit, a.Offset,
	)
}

func getDefaultGrepArgs() grepArgs {
	return grepArgs{
		Pattern: "",
		Glob:    "",
		Limit:   consts.DefaultLimit,
		Offset:  consts.DefaultOffset,
	}
}

func callGrep(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultGrepArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.Pattern == "" {
		return utils.CreateMessageFromError(errors.New("pattern is required"))
	}

	// Get the working directory from the context config
	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	klog.InfoS(
		"Searching files",
		"args",
		structuredArgs.String(),
		"workingDir",
		cfg.WorkingDirectory,
	)

	results, err := grep(ctx, cfg.WorkingDirectory, structuredArgs.Pattern, structuredArgs.Glob)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	// Apply offset and limit
	totalResults := uint64(len(results))
	if structuredArgs.Offset >= totalResults {
		return utils.CreateMessageFromContent("<search_results>\n</search_results>")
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
			"total": len(results),
		},
	)
}

// grep searches for a pattern in files, using rg if available, otherwise grep.
func grep(ctx context.Context, workingDir, pattern, glob string) ([]string, error) {
	_, err := exec.LookPath("rg")
	if err == nil {
		return searchWithRg(ctx, workingDir, pattern, glob)
	}

	_, err = exec.LookPath("grep")
	if err != nil {
		return nil, errors.New("neither rg nor grep is available")
	}

	return searchWithGrep(ctx, workingDir, pattern, glob)
}

// searchWithRg searches for a pattern using ripgrep (rg).
func searchWithRg(ctx context.Context, workingDir, pattern, glob string) ([]string, error) {
	args := []string{
		"--color", "never",
		"--line-number",
		"--with-filename",
		"--no-heading",
	}

	if glob != "" {
		// rg glob will not work with the leading dot and slash, so we need to remove it.
		glob = strings.TrimPrefix(glob, "./")

		args = append(args, "--glob", glob)
	}

	args = append(args, pattern, ".")
	cmd := exec.CommandContext(ctx, "rg", args...)
	cmd.Dir = workingDir

	output, err := cmd.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			// Exit code 1 means no matches found, which is not an error
			if exitError.ExitCode() == 1 {
				return []string{}, nil
			}
		}

		return nil, fmt.Errorf("failed to run rg: %w", err)
	}

	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []string{}, nil
	}

	return lines, nil
}

// searchWithGrep searches for a pattern using grep as a fallback.
func searchWithGrep(ctx context.Context, workingDir, pattern, glob string) ([]string, error) {
	var cmd *exec.Cmd

	if glob != "" {
		// Use find to filter files by glob, then grep
		// find . -wholename "*.go" -type f -exec grep -EHn "pattern" {} +
		findArgs := []string{
			".",
			"-wholename", glob,
			"-type", "f",
			"-exec", "grep",
			"-EHn",
			"--color=never",
			pattern,
			"{}",
			"+",
		}

		//nolint:gosec // use the agent at your own risk
		cmd = exec.CommandContext(ctx, "find", findArgs...)
	} else {
		// Simple grep without glob filtering
		args := []string{
			"-EHrn",
			"--color=never",
			pattern,
			".",
		}

		//nolint:gosec // use the agent at your own risk
		cmd = exec.CommandContext(ctx, "grep", args...)
	}

	cmd.Dir = workingDir

	output, err := cmd.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			// Exit code 1 means no matches found, which is not an error
			if exitError.ExitCode() == 1 {
				return []string{}, nil
			}
		}

		return nil, fmt.Errorf("failed to run grep: %w", err)
	}

	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []string{}, nil
	}

	return lines, nil
}
