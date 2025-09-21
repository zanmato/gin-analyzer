package vuegenerator

import (
	"embed"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
	"unicode"

	"github.com/zanmato/gin-analyzer/internal/parser"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

// InterfaceGenerator generates TypeScript interfaces from parser data
type InterfaceGenerator struct {
	config GeneratorConfig
}

// NewInterfaceGenerator creates a new interface generator
func NewInterfaceGenerator(config GeneratorConfig) *InterfaceGenerator {
	return &InterfaceGenerator{
		config: config,
	}
}

// Generate generates TypeScript interfaces from parser result
func (ig *InterfaceGenerator) Generate(result *parser.ProjectParseResult) ([]GeneratedFile, error) {
	// Filter response types to only include referenced ones
	filteredTypes := ig.filterReferencedTypes(result.ResponseTypes, result.ReferencedTypes)


	// Group response types by package
	packageTypes := ig.groupTypesByPackage(filteredTypes)

	var files []GeneratedFile

	// Generate interface file for each package
	for packageName, types := range packageTypes {
		file, err := ig.generateInterfaceFile(packageName, types)
		if err != nil {
			return nil, fmt.Errorf("failed to generate interface file for package %s: %w", packageName, err)
		}
		files = append(files, file)
	}

	return files, nil
}

// groupTypesByPackage groups response types by their Go package
func (ig *InterfaceGenerator) groupTypesByPackage(responseTypes []parser.ResponseType) map[string][]parser.ResponseType {
	packages := make(map[string][]parser.ResponseType)

	for _, responseType := range responseTypes {
		packageName := responseType.Package
		if packageName == "" {
			packageName = "main"
		}
		packages[packageName] = append(packages[packageName], responseType)
	}

	return packages
}

// filterReferencedTypes filters response types to only include referenced ones
func (ig *InterfaceGenerator) filterReferencedTypes(responseTypes []parser.ResponseType, referencedTypes map[string]bool) []parser.ResponseType {
	// If no referenced types map, return all types (backward compatibility)
	if referencedTypes == nil {
		return responseTypes
	}

	var filtered []parser.ResponseType

	for _, responseType := range responseTypes {
		// Always include anonymous types (they are used inline)
		if responseType.Anonymous {
			filtered = append(filtered, responseType)
			continue
		}

		// Always include enums (they might be used in query params)
		if responseType.IsEnum {
			filtered = append(filtered, responseType)
			continue
		}

		// Include referenced types
		fullName := responseType.Package + "." + responseType.Name
		if referencedTypes[fullName] {
			filtered = append(filtered, responseType)
		}
	}

	return filtered
}

// generateInterfaceFile generates a single TypeScript interface file for a package
func (ig *InterfaceGenerator) generateInterfaceFile(packageName string, types []parser.ResponseType) (GeneratedFile, error) {
	// Create interface data
	data := InterfaceData{
		Package:    packageName,
		FileName:   packageName + ".interfaces.ts",
		Imports:    []TypeImport{},
		Interfaces: []InterfaceDefinition{},
		Enums:      []EnumDefinition{},
		Namespace:  strings.Title(packageName), // Use Title case for namespace
	}

	// Track cross-package imports
	importMap := make(map[string][]string) // package -> []typenames

	// Convert parser types to interface definitions
	for _, responseType := range types {
		if responseType.IsEnum {
			enumDef := ig.convertToEnum(responseType)
			data.Enums = append(data.Enums, enumDef)
		} else {
			interfaceDef := ig.convertToInterfaceWithImports(responseType, packageName, importMap)
			data.Interfaces = append(data.Interfaces, interfaceDef)
		}
	}

	// Convert import map to TypeImport structs
	for importPackage, typeNames := range importMap {
		if importPackage != packageName { // Don't import from same package
			// Remove duplicates and transform type names using existing cleanInterfaceName logic
			uniqueTypes := ig.removeDuplicates(typeNames)
			var transformedTypes []string

			for _, typeName := range uniqueTypes {
				// Transform "Type" from "package.Type" to "PackageType" using existing logic
				transformedTypeName := ig.cleanInterfaceName(importPackage + "." + typeName)
				transformedTypes = append(transformedTypes, transformedTypeName)
			}

			data.Imports = append(data.Imports, TypeImport{
				Types:  transformedTypes,
				Source: fmt.Sprintf("./%s.interfaces", importPackage),
			})
		}
	}

	// Sort interfaces and enums for consistent output
	sort.Slice(data.Interfaces, func(i, j int) bool {
		return data.Interfaces[i].Name < data.Interfaces[j].Name
	})
	sort.Slice(data.Enums, func(i, j int) bool {
		return data.Enums[i].Name < data.Enums[j].Name
	})

	// Generate the file content
	content, err := ig.renderTemplate("interfaces.ts.tmpl", data)
	if err != nil {
		return GeneratedFile{}, fmt.Errorf("failed to render template: %w", err)
	}

	return GeneratedFile{
		Path:    filepath.Join(ig.config.InterfacesDir, data.FileName),
		Content: content,
		Package: packageName,
	}, nil
}

// convertToInterface converts a parser.ResponseType to InterfaceDefinition
func (ig *InterfaceGenerator) convertToInterface(responseType parser.ResponseType) InterfaceDefinition {
	importMap := make(map[string][]string) // dummy map for compatibility
	return ig.convertToInterfaceWithImports(responseType, "", importMap)
}

// convertToInterfaceWithImports converts a parser.ResponseType to InterfaceDefinition while tracking cross-package imports
func (ig *InterfaceGenerator) convertToInterfaceWithImports(responseType parser.ResponseType, currentPackage string, importMap map[string][]string) InterfaceDefinition {
	var fields []FieldData

	for _, field := range responseType.Fields {
		// Clean cross-package types and track imports
		cleanedType, importedTypes := ig.cleanCrossPackageTypes(field.TypescriptType, currentPackage)

		// Add to import map
		for pkg, types := range importedTypes {
			importMap[pkg] = append(importMap[pkg], types...)
		}

		mappedType := ig.mapTypeScriptType(cleanedType)
		fieldData := FieldData{
			Name:           field.Name,
			Type:           field.Type, // Keep the Go type for reference
			TypescriptType: mappedType,
			Optional:       !field.Required || field.IsPointer,
			IsArray:        field.IsArray, // Deprecated but kept for compatibility
			JsonName:       field.JsonName,
		}

		// Use JsonName if available, otherwise use field name
		if fieldData.JsonName == "" {
			fieldData.JsonName = ig.camelCase(field.Name)
		}

		fields = append(fields, fieldData)
	}

	// Clean the interface name to be valid TypeScript
	cleanName := ig.cleanInterfaceName(responseType.Name)

	return InterfaceDefinition{
		Name:        cleanName,
		Fields:      fields,
		IsAnonymous: responseType.Anonymous,
		Comment:     ig.generateInterfaceComment(responseType),
	}
}

// convertToEnum converts a parser.ResponseType to EnumDefinition
func (ig *InterfaceGenerator) convertToEnum(responseType parser.ResponseType) EnumDefinition {
	var values []EnumValue

	for _, enumValue := range responseType.EnumValues {
		values = append(values, EnumValue{
			Name:  enumValue.Name,
			Value: enumValue.Value,
		})
	}

	// Clean the enum name to be valid TypeScript
	cleanName := ig.cleanInterfaceName(responseType.Name)

	return EnumDefinition{
		Name:    cleanName,
		Values:  values,
		Comment: fmt.Sprintf("Enum for %s", cleanName),
	}
}

// cleanInterfaceName cleans interface names to be valid TypeScript identifiers
func (ig *InterfaceGenerator) cleanInterfaceName(name string) string {
	// For cross-package types like "common.Image", transform to "CommonImage"
	// For regular types like "CreateRequestBody", keep as is
	if dotIndex := strings.LastIndex(name, "."); dotIndex != -1 {
		packageName := name[:dotIndex]
		typeName := name[dotIndex+1:]
		// Transform "common.Image" to "CommonImage"
		name = strings.Title(packageName) + typeName
	}

	// Replace any remaining invalid characters
	name = strings.ReplaceAll(name, ".", "")
	name = strings.ReplaceAll(name, "-", "")
	name = strings.ReplaceAll(name, " ", "")

	// Ensure it starts with a capital letter for TypeScript convention
	if len(name) > 0 && !unicode.IsUpper(rune(name[0])) {
		name = strings.Title(name)
	}

	return name
}

// mapTypeScriptType maps Go types to TypeScript types with better handling
func (ig *InterfaceGenerator) mapTypeScriptType(tsType string) string {
	// Remove null union for optional fields (handled by optional marker)
	if strings.HasSuffix(tsType, " | null") {
		return strings.TrimSuffix(tsType, " | null")
	}
	return tsType
}

// generateInterfaceComment generates a comment for an interface
func (ig *InterfaceGenerator) generateInterfaceComment(responseType parser.ResponseType) string {
	if responseType.Anonymous {
		return "Anonymous interface"
	}
	return fmt.Sprintf("Interface for %s", responseType.Name)
}

// camelCase converts a string to camelCase
func (ig *InterfaceGenerator) camelCase(s string) string {
	if s == "" {
		return ""
	}

	// Split by underscores or capitals
	var words []string
	var current strings.Builder

	for i, r := range s {
		if r == '_' {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		} else if i > 0 && r >= 'A' && r <= 'Z' {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
			current.WriteRune(r)
		} else {
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		words = append(words, current.String())
	}

	if len(words) == 0 {
		return strings.ToLower(s)
	}

	// First word lowercase, rest title case
	result := strings.ToLower(words[0])
	for i := 1; i < len(words); i++ {
		result += strings.Title(strings.ToLower(words[i]))
	}

	return result
}

// renderTemplate renders a template with the given data
func (ig *InterfaceGenerator) renderTemplate(templateName string, data interface{}) (string, error) {
	// Create template with helper functions
	tmpl := template.New(templateName).Funcs(template.FuncMap{
		"join": strings.Join,
	})

	// Parse template from embedded filesystem
	templateContent, err := templateFS.ReadFile("templates/" + templateName)
	if err != nil {
		return "", fmt.Errorf("failed to read template %s: %w", templateName, err)
	}

	tmpl, err = tmpl.Parse(string(templateContent))
	if err != nil {
		return "", fmt.Errorf("failed to parse template %s: %w", templateName, err)
	}

	// Execute template
	var result strings.Builder
	if err := tmpl.Execute(&result, data); err != nil {
		return "", fmt.Errorf("failed to execute template %s: %w", templateName, err)
	}

	return result.String(), nil
}

// cleanCrossPackageTypes cleans TypeScript types containing cross-package references
// Returns the cleaned type and a map of imports needed (package -> []types)
func (ig *InterfaceGenerator) cleanCrossPackageTypes(tsType string, currentPackage string) (string, map[string][]string) {
	imports := make(map[string][]string)

	// Look for patterns like "package.Type" or "package.Type[]"
	// This regex finds package.Type patterns
	packageTypeRegex := `(\w+)\.(\w+)`
	re := regexp.MustCompile(packageTypeRegex)

	result := re.ReplaceAllStringFunc(tsType, func(match string) string {
		parts := strings.Split(match, ".")
		if len(parts) == 2 {
			packageName := parts[0]
			typeName := parts[1]

			// Only track imports from other packages
			if packageName != currentPackage {
				imports[packageName] = append(imports[packageName], typeName)
				// Transform "package.Type" to "PackageType" using existing cleanInterfaceName logic
				transformedTypeName := ig.cleanInterfaceName(match)
				return transformedTypeName
			}

			// Return just the type name without package prefix for same package
			return typeName
		}
		return match
	})

	return result, imports
}

// removeDuplicates removes duplicate strings from a slice
func (ig *InterfaceGenerator) removeDuplicates(slice []string) []string {
	keys := make(map[string]bool)
	var result []string

	for _, item := range slice {
		if !keys[item] {
			keys[item] = true
			result = append(result, item)
		}
	}

	return result
}
