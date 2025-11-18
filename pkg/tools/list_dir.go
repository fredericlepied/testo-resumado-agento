package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/klaskosk/testo-resumado-agento/pkg/config"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/consts"
	"github.com/klaskosk/testo-resumado-agento/pkg/tools/utils"
	ollamaapi "github.com/ollama/ollama/api"
	"k8s.io/klog/v2"
)

// ToolListDir is a tool that lists a directory and returns the contents.
var ToolListDir = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name:        "list_dir",
			Description: "List a directory and return the contents. If a line is a directory, it will be suffixed with a slash.",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"dir": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The directory to list, relative to the current working directory.",
					},
					"limit": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The maximum number of items to list. Defaults to %d",
							consts.DefaultLimit,
						),
					},
					"offset": {
						Type: ollamaapi.PropertyType{consts.PropertyTypeNumber},
						Description: fmt.Sprintf(
							"The offset to start listing from. Defaults to %d",
							consts.DefaultOffset,
						),
					},
				},
				Required: []string{"dir"},
			},
		},
	},
	Handler: callListDir,
}

type listDirArgs struct {
	Dir    string `mapstructure:"dir"`
	Limit  uint64 `mapstructure:"limit"`
	Offset uint64 `mapstructure:"offset"`
}

func (a listDirArgs) String() string {
	return fmt.Sprintf("dir=%q limit=%d offset=%d", a.Dir, a.Limit, a.Offset)
}

func getDefaultListArgs() listDirArgs {
	return listDirArgs{
		Dir:    "",
		Limit:  consts.DefaultLimit,
		Offset: consts.DefaultOffset,
	}
}

func callListDir(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultListArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.Dir == "" {
		return utils.CreateMessageFromError(errors.New("dir is required"))
	}

	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	dirPath, err := utils.EnsureRelativePath(structuredArgs.Dir, cfg.WorkingDirectory)
	if err != nil {
		return utils.CreateMessageFromError(
			fmt.Errorf("failed to ensure relative path: %w", err),
		)
	}

	klog.InfoS(
		"Listing directory",
		"args",
		listDirArgs{
			Dir:    dirPath,
			Limit:  structuredArgs.Limit,
			Offset: structuredArgs.Offset,
		}.String(),
	)

	dirContents, totalCount, err := readDirectoryContents(
		cfg.WorkingDirectory,
		dirPath,
		structuredArgs.Limit,
		structuredArgs.Offset,
	)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	content := strings.Join(dirContents, "\n")

	return utils.CreateMessageFromContentWithParameters(
		"dir_contents",
		content,
		map[string]any{
			"count": len(dirContents),
			"total": totalCount,
		},
	)
}

// readDirectoryContents reads the contents of a directory using os.OpenRoot and fs.ReadDir. It opens the root at
// workingDir and reads the relative targetDir within it. It returns the formatted directory entries, total count, and
// any error encountered.
func readDirectoryContents(
	workingDir string,
	targetDir string,
	limit uint64,
	offset uint64,
) ([]string, int, error) {
	root, err := os.OpenRoot(workingDir)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to open working directory root: %w", err)
	}

	defer func() {
		closeErr := root.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"failed to close directory root",
				"workingDir",
				workingDir,
			)
		}
	}()

	dirEntries, err := fs.ReadDir(root.FS(), targetDir)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read directory: %w", err)
	}

	totalCount := len(dirEntries)

	if uint64(totalCount) <= offset {
		return nil, totalCount, errors.New(
			"offset is greater than the number of items in the directory",
		)
	}

	dirContents := make([]string, 0, limit)

	for i, dirEntry := range dirEntries[offset:] {
		if i < 0 || uint64(i) >= limit {
			break
		}

		name := dirEntry.Name()

		if dirEntry.IsDir() {
			name += "/"
		}

		dirContents = append(dirContents, name)
	}

	return dirContents, totalCount, nil
}
