package main

import (
	"log"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/alecthomas/kong"
	"github.com/zanmato/gin-analyzer/internal/vuegenerator"
)

var CLI struct {
	RoutingFile string `kong:"arg,help='Path to routing file',type='existingfile'"`
	ProjectRoot string `kong:"optional,help='Project root directory',type='existingdir'"`

	// Output options
	ComposablesDir string `kong:"help='Output directory for Vue composables',default='./generated/composables'"`
	InterfacesDir  string `kong:"help='Output directory for TypeScript interfaces',default='./generated/interfaces'"`

	// Configuration options
	StripRoutePrefix string `kong:"help='Strip prefix from route paths'"`
}

func main() {
	logger, err := zap.NewDevelopment()
	if err != nil {
		log.Fatalf("can't initialize zap logger: %v", err)
	}

	defer logger.Sync() // Flushes buffer, if any

	kong.Parse(&CLI)

	// Create generator configuration
	config := vuegenerator.GeneratorConfig{
		ComposablesDir:   CLI.ComposablesDir,
		InterfacesDir:    CLI.InterfacesDir,
		StripRoutePrefix: CLI.StripRoutePrefix,
		BaseDir:          filepath.Join(CLI.ComposablesDir, ".."),
	}

	// Generate Vue composables and TypeScript interfaces
	result, err := vuegenerator.GenerateFromProject(CLI.RoutingFile, CLI.ProjectRoot, config)
	if err != nil {
		logger.Fatal("failed to generate project", zap.Error(err))
	}

	logger.Info("Generation complete",
		zap.Int("totalRoutes", result.TotalRoutes),
		zap.Int("totalTypes", result.TotalTypes),
		zap.Int("generatedComposables", result.GeneratedComposables),
	)

	for _, file := range result.InterfaceFiles {
		logger.Info("Generated interface file", zap.String("path", file.Path))
	}
	for _, file := range result.ComposableFiles {
		logger.Info("Generated composable file", zap.String("path", file.Path))
	}
	for _, file := range result.UtilsFiles {
		logger.Info("Generated utils file", zap.String("path", file.Path))
	}

	if len(result.Errors) > 0 {
		logger.Error("Generation finished with errors")
		for _, err := range result.Errors {
			logger.Error(err.Error())
		}
	}
}
