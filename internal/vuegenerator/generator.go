package vuegenerator

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/zanmato/gin-analyzer/internal/parser"
)

// Generator orchestrates the generation of Vue composables and TypeScript interfaces
type Generator struct {
	config               GeneratorConfig
	interfaceGenerator   *InterfaceGenerator
	composableGenerator  *ComposableGenerator
	utilsGenerator       *UtilsGenerator
}

// NewGenerator creates a new Vue generator
func NewGenerator(config GeneratorConfig) *Generator {
	return &Generator{
		config:              config,
		interfaceGenerator:  NewInterfaceGenerator(config),
		composableGenerator: NewComposableGenerator(config),
		utilsGenerator:      NewUtilsGenerator(config),
	}
}

// Generate generates both TypeScript interfaces and Vue composables
func (g *Generator) Generate(result *parser.ProjectParseResult) (*GenerationResult, error) {
	genResult := &GenerationResult{
		TotalRoutes: len(result.Routes),
		TotalTypes:  len(result.ResponseTypes),
	}

	// Create output directories
	if err := g.createOutputDirectories(); err != nil {
		return nil, fmt.Errorf("failed to create output directories: %w", err)
	}

	// Generate TypeScript interfaces
	interfaceFiles, err := g.interfaceGenerator.Generate(result)
	if err != nil {
		genResult.Errors = append(genResult.Errors, fmt.Errorf("interface generation failed: %w", err))
	} else {
		genResult.InterfaceFiles = interfaceFiles
	}

	// Generate Vue composables
	composableFiles, err := g.composableGenerator.Generate(result)
	if err != nil {
		genResult.Errors = append(genResult.Errors, fmt.Errorf("composable generation failed: %w", err))
	} else {
		genResult.ComposableFiles = composableFiles
		genResult.GeneratedComposables = len(composableFiles)
	}

	// Generate utils file
	utilsFiles, err := g.utilsGenerator.Generate(result)
	if err != nil {
		genResult.Errors = append(genResult.Errors, fmt.Errorf("utils generation failed: %w", err))
	} else {
		genResult.UtilsFiles = utilsFiles
	}

	// Write all files to disk
	if err := g.writeFiles(genResult); err != nil {
		genResult.Errors = append(genResult.Errors, fmt.Errorf("failed to write files: %w", err))
	}

	return genResult, nil
}

// createOutputDirectories creates the necessary output directories
func (g *Generator) createOutputDirectories() error {
	dirs := []string{
		g.config.ComposablesDir,
		g.config.InterfacesDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	return nil
}

// writeFiles writes all generated files to disk
func (g *Generator) writeFiles(result *GenerationResult) error {
	// Write interface files
	for _, file := range result.InterfaceFiles {
		if err := g.writeFile(file); err != nil {
			return fmt.Errorf("failed to write interface file %s: %w", file.Path, err)
		}
	}

	// Write composable files
	for _, file := range result.ComposableFiles {
		if err := g.writeFile(file); err != nil {
			return fmt.Errorf("failed to write composable file %s: %w", file.Path, err)
		}
	}

	// Write utils files
	for _, file := range result.UtilsFiles {
		if err := g.writeFile(file); err != nil {
			return fmt.Errorf("failed to write utils file %s: %w", file.Path, err)
		}
	}

	return nil
}

// writeFile writes a single file to disk
func (g *Generator) writeFile(file GeneratedFile) error {
	// Ensure directory exists
	dir := filepath.Dir(file.Path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	// Write file
	if err := os.WriteFile(file.Path, []byte(file.Content), 0644); err != nil {
		return fmt.Errorf("failed to write file %s: %w", file.Path, err)
	}

	return nil
}

// GenerateFromProject is a convenience method to parse and generate from project paths
func GenerateFromProject(routerFile, projectRoot string, config GeneratorConfig) (*GenerationResult, error) {
	// Parse the project
	projectParser := parser.NewProjectParser(routerFile, projectRoot)
	parseResult, err := projectParser.Parse()
	if err != nil {
		return nil, fmt.Errorf("failed to parse project: %w", err)
	}

	// Generate Vue code
	generator := NewGenerator(config)
	return generator.Generate(parseResult)
}