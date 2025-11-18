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

// ToolSaveDocument is a tool that saves a document to the document directory.
var ToolSaveDocument = ToolDefinition{
	OllamaTool: ollamaapi.Tool{
		Type: "function",
		Function: ollamaapi.ToolFunction{
			Name: "save_document",
			Description: "Save a document to the document directory." +
				" The document will be saved as a markdown file with the given ID as the filename.",
			Parameters: ollamaapi.ToolFunctionParameters{
				Type: consts.PropertyTypeObject,
				Properties: map[string]ollamaapi.ToolProperty{
					"id": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The unique identifier for the document. This will be used as the filename (with .md extension).",
					},
					"document": {
						Type:        ollamaapi.PropertyType{consts.PropertyTypeString},
						Description: "The content of the document to save.",
					},
				},
				Required: []string{"id", "document"},
			},
		},
	},
	Handler: callSaveDocument,
}

type saveDocumentArgs struct {
	ID       string `mapstructure:"id"`
	Document string `mapstructure:"document"`
}

func (a saveDocumentArgs) String() string {
	return fmt.Sprintf("id=%q documentLength=%d", a.ID, len(a.Document))
}

func getDefaultSaveDocumentArgs() saveDocumentArgs {
	return saveDocumentArgs{
		ID:       "",
		Document: "",
	}
}

func callSaveDocument(ctx context.Context, args map[string]any) ollamaapi.Message {
	structuredArgs := getDefaultSaveDocumentArgs()

	err := mapstructure.Decode(args, &structuredArgs)
	if err != nil {
		return utils.CreateMessageFromError(fmt.Errorf("failed to decode arguments: %w", err))
	}

	if structuredArgs.ID == "" {
		return utils.CreateMessageFromError(errors.New("id is required"))
	}

	if structuredArgs.Document == "" {
		return utils.CreateMessageFromError(errors.New("document is required"))
	}

	cfg := config.FromContext(ctx)
	if cfg == nil {
		return utils.CreateMessageFromError(errors.New("config not found in context"))
	}

	klog.InfoS(
		"Saving document",
		"args",
		structuredArgs.String(),
		"documentDirectory",
		cfg.DocumentDirectory,
	)

	err = saveDocument(
		cfg.DocumentDirectory,
		structuredArgs.ID,
		structuredArgs.Document,
	)
	if err != nil {
		return utils.CreateMessageFromError(err)
	}

	return utils.CreateMessageFromContent(
		fmt.Sprintf("Document saved successfully as %s.md", structuredArgs.ID),
	)
}

// saveDocument saves the document to the document directory. It creates a markdown file with the given ID as the
// filename.
func saveDocument(documentDir, id, document string) error {
	filename := id + ".md"

	root, err := os.OpenRoot(documentDir)
	if err != nil {
		return fmt.Errorf("failed to open document directory: %w", err)
	}

	defer func() {
		closeErr := root.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"Failed to close root",
				"filename",
				filename,
				"error",
				closeErr,
			)
		}
	}()

	file, err := root.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}

	defer func() {
		closeErr := file.Close()
		if closeErr != nil {
			klog.ErrorS(
				closeErr,
				"Failed to close file",
				"filename",
				filename,
				"error",
				closeErr,
			)
		}
	}()

	_, err = file.WriteString(document)
	if err != nil {
		return fmt.Errorf("failed to write to file: %w", err)
	}

	return nil
}
