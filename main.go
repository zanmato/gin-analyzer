package main

import (
	"log"
	"path/filepath"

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
		log.Fatalf("failed to generate project %v", err)
	}

	log.Printf("Generation complete, total routes: %d, total types: %d, generated composables: %d",
		result.TotalRoutes,
		result.TotalTypes,
		result.GeneratedComposables,
	)

	for _, file := range result.InterfaceFiles {
		log.Printf("Generated interface file: %s", file.Path)
	}
	for _, file := range result.ComposableFiles {
		log.Printf("Generated composable file: %s", file.Path)
	}
	for _, file := range result.UtilsFiles {
		log.Printf("Generated utils file: %s", file.Path)
	}

	if len(result.Errors) > 0 {
		log.Printf("Generation finished with errors %#v", result.Errors)
	}
}
