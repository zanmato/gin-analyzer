package vuegenerator

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/zanmato/gin-analyzer/internal/parser"
)

// UtilsGenerator generates the utils.ts file with common utilities and types
type UtilsGenerator struct {
	config GeneratorConfig
}

// NewUtilsGenerator creates a new utils generator
func NewUtilsGenerator(config GeneratorConfig) *UtilsGenerator {
	return &UtilsGenerator{
		config: config,
	}
}

// Generate generates the utils.ts file
func (ug *UtilsGenerator) Generate(result *parser.ProjectParseResult) ([]GeneratedFile, error) {
	// Load the template
	tmpl, err := template.ParseFS(templateFS, "templates/utils.ts.tmpl")
	if err != nil {
		return nil, fmt.Errorf("failed to parse utils template: %w", err)
	}

	// Template data (currently empty as the utils template is static)
	templateData := struct {
		Config GeneratorConfig
	}{
		Config: ug.config,
	}

	// Execute template
	var content strings.Builder
	if err := tmpl.Execute(&content, templateData); err != nil {
		return nil, fmt.Errorf("failed to execute utils template: %w", err)
	}

	// Generate file path
	filePath := filepath.Join(ug.config.BaseDir, "utils.ts")

	file := GeneratedFile{
		Path:    filePath,
		Content: content.String(),
		Package: "utils",
	}

	return []GeneratedFile{file}, nil
}