package vuegenerator

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/zanmato/gin-analyzer/internal/parser"
)

// ComposableGenerator generates Vue composables from parser data
type ComposableGenerator struct {
	config GeneratorConfig
}

// NewComposableGenerator creates a new composable generator
func NewComposableGenerator(config GeneratorConfig) *ComposableGenerator {
	return &ComposableGenerator{
		config: config,
	}
}

// Generate generates Vue composables from parser result
func (cg *ComposableGenerator) Generate(result *parser.ProjectParseResult) ([]GeneratedFile, error) {
	// Group routes by their route groups to create composables
	composableGroups := cg.groupRoutesByComposable(result.Routes)

	var files []GeneratedFile

	// Generate composable file for each group
	for _, composableData := range composableGroups {
		file, err := cg.generateComposableFile(composableData)
		if err != nil {
			return nil, fmt.Errorf("failed to generate composable %s: %w", composableData.ComposableName, err)
		}
		files = append(files, file)
	}

	return files, nil
}

// groupRoutesByComposable groups routes to create composable groups
func (cg *ComposableGenerator) groupRoutesByComposable(routes []parser.Route) []ComposableData {
	// Group routes by their path prefix (segments before first parameter)
	groupMap := make(map[string][]parser.Route)

	for _, route := range routes {
		// Extract prefix from route path (e.g., "/api/product/items/:id" -> "product-items")
		prefix := cg.extractRoutePrefix(route.Path)
		groupMap[prefix] = append(groupMap[prefix], route)
	}

	var composables []ComposableData

	// Create composable data for each group
	for key, groupRoutes := range groupMap {
		composableData := cg.createComposableData(key, groupRoutes)
		composables = append(composables, composableData)
	}

	// Sort composables for consistent output
	sort.Slice(composables, func(i, j int) bool {
		return composables[i].ComposableName < composables[j].ComposableName
	})

	return composables
}

// createComposableKey creates a unique key for composable grouping based on path segments
func (cg *ComposableGenerator) createComposableKey(routeGroups []string) string {
	// This function is called with routeGroups from the parser,
	// but we need to create our own grouping based on path segments.
	// For now, return "root" - the actual grouping will be done in groupRoutesByComposable
	return "root"
}

// extractRoutePrefix extracts route prefix for grouping based on path segments before first parameter
func (cg *ComposableGenerator) extractRoutePrefix(path string) string {
	// Strip the configured prefix - need to handle cases where prefix doesn't start with /
	if cg.config.StripRoutePrefix != "" {
		stripPrefix := cg.config.StripRoutePrefix
		if !strings.HasPrefix(stripPrefix, "/") {
			stripPrefix = "/" + stripPrefix
		}
		path = strings.TrimPrefix(path, stripPrefix)
	}

	// Remove leading/trailing slashes and split
	cleanPath := strings.Trim(path, "/")
	if cleanPath == "" {
		return "root"
	}

	parts := strings.Split(cleanPath, "/")
	var prefixParts []string

	// Include path segments until we hit a parameter (starting with :)
	for _, part := range parts {
		if strings.HasPrefix(part, ":") {
			break
		}
		prefixParts = append(prefixParts, part)
	}

	if len(prefixParts) == 0 {
		return "root"
	}

	return strings.Join(prefixParts, "-")
}

// createComposableData creates ComposableData from a group of routes
func (cg *ComposableGenerator) createComposableData(key string, routes []parser.Route) ComposableData {
	// Generate composable name (e.g., "api.users" -> "useApiUsersApi")
	composableName := cg.generateComposableName(key)
	interfaceName := cg.generateInterfaceName(composableName)
	fileName := composableName + ".ts"

	// Convert routes to route data
	var routeData []RouteData
	var typeImports []TypeImport
	var queryParamInterfaces []InterfaceData

	// Track unique type imports
	importMap := make(map[string][]string) // source -> types

	for _, route := range routes {
		rd := cg.convertToRouteData(route)
		routeData = append(routeData, rd)

		// Collect type imports
		if rd.RequestBody != nil {
			source := rd.RequestBody.ImportSource
			if source != "" {
				importMap[source] = append(importMap[source], rd.RequestBody.Name)
			}
		}

		if rd.Response != nil {
			source := rd.Response.ImportSource
			if source != "" {
				importMap[source] = append(importMap[source], rd.Response.Name)
			}
		}

		// Collect query param interfaces (inline)
		if len(rd.QueryParams) > 0 {
			queryInterface := cg.createQueryParamInterface(rd)
			queryParamInterfaces = append(queryParamInterfaces, queryInterface)

			// Check for types used in query parameter fields that need importing
			for _, param := range rd.QueryParams {
				// Extract base type (remove | null, [], etc.)
				baseType := cg.extractBaseType(param.Type)
				if cg.needsImport(baseType) {
					// Find the import source for this type
					source := cg.findTypeImportSource(baseType)
					if source != "" {
						importMap[source] = append(importMap[source], baseType)
					}
				}
			}
		}
	}

	// Convert import map to TypeImport slice
	for source, types := range importMap {
		// Remove duplicates
		uniqueTypes := cg.removeDuplicates(types)
		sort.Strings(uniqueTypes)
		
		// Determine if this is a namespace import by checking the source path
		// e.g., "@/interfaces/customer.interfaces" -> namespace "Customer"
		var importNamespace bool
		var namespace string
		if strings.HasPrefix(source, "@/interfaces/") && strings.HasSuffix(source, ".interfaces") {
			filename := strings.TrimPrefix(source, "@/interfaces/")
			filename = strings.TrimSuffix(filename, ".interfaces")
			namespace = strings.Title(filename)
			importNamespace = true
		}
		
		typeImports = append(typeImports, TypeImport{
			Types:           uniqueTypes,
			Source:          source,
			ImportNamespace: importNamespace,
			Namespace:       namespace,
		})
	}

	var routeGroups []string
	if len(routes) > 0 {
		routeGroups = routes[0].RouteGroups
	}

	return ComposableData{
		ComposableName:       composableName,
		InterfaceName:        interfaceName,
		FileName:             fileName,
		RouteGroups:          routeGroups,
		Routes:               routeData,
		TypeImports:          typeImports,
		QueryParamInterfaces: queryParamInterfaces,
		Config:               cg.config,
	}
}

// generateComposableName generates a composable name from route prefix
func (cg *ComposableGenerator) generateComposableName(key string) string {
	if key == "root" {
		return "useRootApi"
	}

	// Convert "product-items" -> "useProductItemsApi"
	// Convert "order-shipments" -> "useOrderShipmentsApi"
	parts := strings.Split(key, "-")
	var name strings.Builder
	name.WriteString("use")

	for _, part := range parts {
		name.WriteString(strings.Title(part))
	}
	name.WriteString("Api")

	return name.String()
}

// generateInterfaceName generates an interface name from composable name
func (cg *ComposableGenerator) generateInterfaceName(composableName string) string {
	// "useApiUsersApi" -> "ApiUsersApiInterface"
	name := strings.TrimPrefix(composableName, "use")
	return name + "Interface"
}

// convertToRouteData converts parser.Route to RouteData
func (cg *ComposableGenerator) convertToRouteData(route parser.Route) RouteData {
	rd := RouteData{
		Method: route.Method,
		Path:   route.Path,
		Route:  &route,
	}

	// Generate method name
	rd.MethodName = cg.generateMethodName(route.Handler, route.Method, route.Path)

	// Extract path parameters
	rd.PathParams = cg.extractPathParams(route.Path)

	// Process query parameters
	if route.QueryParams != nil {
		rd.QueryParams = cg.convertFieldsToParams(route.QueryParams.Fields, "query")
	}

	// Process request body
	if route.RequestBody != nil {
		rd.RequestBody = &TypeReference{
			Name:         route.RequestBody.Name,
			IsArray:      route.RequestBody.IsArray,
			IsOptional:   false,
			ImportSource: cg.generateImportSource(route.RequestBody.Package),
			Package:      route.RequestBody.Package,
		}
	}

	// Process response
	if route.Response != nil {
		rd.Response = &TypeReference{
			Name:         route.Response.Name,
			IsArray:      route.Response.IsArray,
			IsOptional:   false,
			ImportSource: cg.generateImportSource(route.Response.Package),
			Package:      route.Response.Package,
		}
	}

	// Generate method signature and implementation
	rd.MethodSignature = cg.generateMethodSignature(rd)
	rd.MethodImplementation = cg.generateMethodImplementation(rd)

	return rd
}

// generateMethodName generates a method name based on handler, HTTP method, and path
// Adapted from the existing generators/vue_templates.go logic
func (cg *ComposableGenerator) generateMethodName(handler, httpMethod, path string) string {
	// Extract function name from handler (e.g., "product.ProductShow" -> "ProductShow")
	parts := strings.Split(handler, ".")
	funcName := handler
	var pkgName string
	if len(parts) > 1 {
		pkgName = parts[0]
		funcName = parts[len(parts)-1]
	}

	// Handle Index methods
	if funcName == "Index" && pkgName != "" {
		return "get" + strings.Title(cg.pluralize(pkgName))
	}
	if strings.HasSuffix(funcName, "Index") {
		base := strings.TrimSuffix(funcName, "Index")
		return "get" + strings.Title(cg.pluralize(base))
	}

	// Handle anonymous functions - generate name from HTTP method + path segments
	if funcName == "anonymous" {
		return cg.generateAnonymousMethodName(httpMethod, path)
	}

	// Convert to camelCase properly
	return cg.camelCase(funcName)
}

// generateAnonymousMethodName generates a descriptive method name for anonymous handlers
func (cg *ComposableGenerator) generateAnonymousMethodName(httpMethod, path string) string {
	// Strip the configured prefix to get the meaningful part
	if cg.config.StripRoutePrefix != "" {
		stripPrefix := cg.config.StripRoutePrefix
		if !strings.HasPrefix(stripPrefix, "/") {
			stripPrefix = "/" + stripPrefix
		}
		path = strings.TrimPrefix(path, stripPrefix)
	}

	// Remove leading/trailing slashes and split
	cleanPath := strings.Trim(path, "/")
	if cleanPath == "" {
		// Root path - use generic method name
		switch httpMethod {
		case "GET":
			return "get"
		case "POST":
			return "create"
		case "PUT":
			return "update"
		case "DELETE":
			return "delete"
		case "PATCH":
			return "patch"
		default:
			return strings.ToLower(httpMethod)
		}
	}

	parts := strings.Split(cleanPath, "/")
	var meaningfulParts []string

	// Include path segments until we hit a parameter (starting with :)
	// but include all segments for method naming (unlike composable grouping)
	for _, part := range parts {
		if strings.HasPrefix(part, ":") {
			break
		}
		// Convert kebab-case to words: "to-do-count" -> ["to", "do", "count"]
		if strings.Contains(part, "-") {
			subParts := strings.Split(part, "-")
			meaningfulParts = append(meaningfulParts, subParts...)
		} else {
			meaningfulParts = append(meaningfulParts, part)
		}
	}

	// Build method name: httpMethod + MeaningfulParts
	var methodName strings.Builder

	// Add HTTP method prefix
	switch httpMethod {
	case "GET":
		methodName.WriteString("get")
	case "POST":
		methodName.WriteString("create")
	case "PUT":
		methodName.WriteString("update")
	case "DELETE":
		methodName.WriteString("delete")
	case "PATCH":
		methodName.WriteString("patch")
	default:
		methodName.WriteString(strings.ToLower(httpMethod))
	}

	// Add meaningful path parts
	for _, part := range meaningfulParts {
		methodName.WriteString(strings.Title(part))
	}

	return methodName.String()
}

// pluralize converts a singular word to plural (basic implementation)
func (cg *ComposableGenerator) pluralize(word string) string {
	if word == "" {
		return word
	}

	// Simple pluralization rules
	if strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") || strings.HasSuffix(word, "z") {
		return word + "es"
	}
	if strings.HasSuffix(word, "y") {
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

// extractPathParams extracts path parameters from a route path
func (cg *ComposableGenerator) extractPathParams(path string) []ParamData {
	var params []ParamData
	parts := strings.Split(path, "/")

	for _, part := range parts {
		if strings.HasPrefix(part, ":") {
			paramName := strings.TrimPrefix(part, ":")
			params = append(params, ParamData{
				Name:     paramName,
				Type:     "string", // Default to string for path params
				Optional: false,    // Path params are required
				Source:   "path",
			})
		}
	}

	return params
}

// convertFieldsToParams converts parser field info to parameter data
func (cg *ComposableGenerator) convertFieldsToParams(fields []parser.FieldInfo, source string) []ParamData {
	var params []ParamData

	for _, field := range fields {
		params = append(params, ParamData{
			Name:     cg.camelCase(field.JsonName),
			Type:     field.TypescriptType,
			Optional: !field.Required,
			Source:   source,
		})
	}

	return params
}

// generateImportSource generates import source for a package
func (cg *ComposableGenerator) generateImportSource(packageName string) string {
	if packageName == "" {
		return ""
	}
	// Don't import from gin package (built-in types)
	if packageName == "gin" {
		return ""
	}
	return fmt.Sprintf("@/interfaces/%s.interfaces", packageName)
}

// generateMethodSignature generates TypeScript method signature
func (cg *ComposableGenerator) generateMethodSignature(rd RouteData) string {
	var requiredParams []string
	var optionalParams []string

	// Add path parameters (always required)
	for _, param := range rd.PathParams {
		requiredParams = append(requiredParams, fmt.Sprintf("%s: %s", param.Name, param.Type))
	}

	// Add request body (required if present)
	if rd.RequestBody != nil {
		bodyParam := "body"
		bodyType := "any" // As requested by user, request bodies should be 'any'
		requiredParams = append(requiredParams, fmt.Sprintf("%s: %s", bodyParam, bodyType))
	}

	// Add query parameters (always optional)
	if len(rd.QueryParams) > 0 {
		queryTypeName := strings.Title(rd.MethodName) + "QueryParams"
		optionalParams = append(optionalParams, fmt.Sprintf("queryParams?: %s", queryTypeName))
	}

	// Combine required parameters first, then optional parameters
	var allParams []string
	allParams = append(allParams, requiredParams...)
	allParams = append(allParams, optionalParams...)

	// Generate return type - all methods return Promise<ApiResponse<T>>
	responseType := "any" // Default to 'any' for routes without detected response types
	if rd.Response != nil {
		responseType = cg.prefixTypeWithNamespace(rd.Response.Name, rd.Response.Package)
		if rd.Response.IsArray {
			responseType += "[]"
		}
	}
	returnType := fmt.Sprintf("Promise<ApiResponse<%s>>", responseType)

	paramStr := strings.Join(allParams, ", ")
	return fmt.Sprintf("(%s) => %s", paramStr, returnType)
}

// generateMethodImplementation generates the method implementation
func (cg *ComposableGenerator) generateMethodImplementation(rd RouteData) string {
	// Build function parameters list
	var funcParams []string

	// Add path parameters
	for _, param := range rd.PathParams {
		funcParams = append(funcParams, param.Name)
	}

	// Add query parameters (as optional object)
	if len(rd.QueryParams) > 0 {
		funcParams = append(funcParams, "queryParams")
	}

	// Add request body
	if rd.RequestBody != nil {
		funcParams = append(funcParams, "body")
	}

	// Build options object for apiRequest
	var options []string

	// Add path params
	if len(rd.PathParams) > 0 {
		pathParams := make([]string, len(rd.PathParams))
		for i, param := range rd.PathParams {
			pathParams[i] = fmt.Sprintf("%s: %s", param.Name, param.Name)
		}
		options = append(options, fmt.Sprintf("pathParams: { %s }", strings.Join(pathParams, ", ")))
	}

	// Add query params
	if len(rd.QueryParams) > 0 {
		options = append(options, "queryParams")
	}

	// Add body
	if rd.RequestBody != nil {
		options = append(options, "body")
	}

	optionStr := ""
	if len(options) > 0 {
		optionStr = fmt.Sprintf(", { %s }", strings.Join(options, ", "))
	}

	// Generate the function wrapper - apiRequest returns a function, so we call it
	funcParamsStr := strings.Join(funcParams, ", ")

	// Determine the type parameter for apiRequest
	typeParam := "any" // Default to 'any' for routes without detected response types
	if rd.Response != nil {
		responseType := cg.prefixTypeWithNamespace(rd.Response.Name, rd.Response.Package)
		if rd.Response.IsArray {
			responseType += "[]"
		}
		typeParam = responseType
	}

	apiCall := fmt.Sprintf("apiRequest<%s>(loading, error, HttpMethod.%s, '%s'%s)",
		typeParam, rd.Method, rd.Path, optionStr)

	return fmt.Sprintf("(%s) => %s()", funcParamsStr, apiCall)
}

// prefixTypeWithNamespace prefixes a type name with its namespace if needed
func (cg *ComposableGenerator) prefixTypeWithNamespace(typeName, packageName string) string {
	// For anonymous types or empty package names, don't add namespace prefix
	if packageName == "" {
		return typeName
	}
	
	// For all packages including "main", prefix with namespace
	// e.g., "Customer" from "customer" package becomes "Customer.Customer"
	// e.g., "HandlerRequestBody" from "main" package becomes "Main.HandlerRequestBody"
	namespace := strings.Title(packageName)
	return fmt.Sprintf("%s.%s", namespace, typeName)
}

// createQueryParamInterface creates an inline query parameter interface
func (cg *ComposableGenerator) createQueryParamInterface(rd RouteData) InterfaceData {
	interfaceName := strings.Title(rd.MethodName) + "QueryParams"

	var fields []FieldData
	for _, param := range rd.QueryParams {
		// Process the type to add namespace prefixes for custom types
		processedType := cg.processTypeForNamespacing(param.Type)

		fields = append(fields, FieldData{
			Name:     strings.Title(param.Name),
			Type:     processedType,
			Optional: param.Optional,
			JsonName: param.Name,
		})
	}

	return InterfaceData{
		FileName: "", // Inline interface
		Interfaces: []InterfaceDefinition{
			{
				Name:   interfaceName,
				Fields: fields,
			},
		},
	}
}

// generateComposableFile generates a single composable file
func (cg *ComposableGenerator) generateComposableFile(data ComposableData) (GeneratedFile, error) {
	// Prepare template data
	templateData := struct {
		ComposableName       string
		InterfaceName        string
		TypeImports          []string
		QueryParamInterfaces string
		Methods              []struct {
			Name           string
			Signature      string
			Implementation string
		}
		Config GeneratorConfig
	}{
		ComposableName: data.ComposableName,
		InterfaceName:  data.InterfaceName,
		Config:         cg.config,
	}

	// Convert type imports to string slice
	for _, imp := range data.TypeImports {
		var impStr string
		if imp.ImportNamespace {
			// Import entire namespace
			impStr = fmt.Sprintf("import * as %s from '%s'", imp.Namespace, imp.Source)
		} else {
			// Import individual types
			impStr = fmt.Sprintf("import type { %s } from '%s'", strings.Join(imp.Types, ", "), imp.Source)
		}
		templateData.TypeImports = append(templateData.TypeImports, impStr)
	}

	// Generate query param interfaces string
	var queryInterfaces []string
	for _, qi := range data.QueryParamInterfaces {
		for _, iface := range qi.Interfaces {
			var fields []string
			for _, field := range iface.Fields {
				optional := ""
				if field.Optional {
					optional = "?"
				}
				arrayMarker := ""
				if field.IsArray {
					arrayMarker = "[]"
				}
				fields = append(fields, fmt.Sprintf("  %s%s: %s%s", field.JsonName, optional, field.Type, arrayMarker))
			}
			queryInterface := fmt.Sprintf("interface %s extends QueryParams {\n%s\n}", iface.Name, strings.Join(fields, "\n"))
			queryInterfaces = append(queryInterfaces, queryInterface)
		}
	}
	templateData.QueryParamInterfaces = strings.Join(queryInterfaces, "\n\n")

	// Convert route data to methods
	for _, route := range data.Routes {
		templateData.Methods = append(templateData.Methods, struct {
			Name           string
			Signature      string
			Implementation string
		}{
			Name:           route.MethodName,
			Signature:      route.MethodSignature,
			Implementation: route.MethodImplementation,
		})
	}

	// Render template
	content, err := cg.renderTemplate("composable.ts.tmpl", templateData)
	if err != nil {
		return GeneratedFile{}, fmt.Errorf("failed to render template: %w", err)
	}

	packageName := "main"
	if len(data.RouteGroups) > 0 {
		packageName = data.RouteGroups[0]
	}

	return GeneratedFile{
		Path:    filepath.Join(cg.config.ComposablesDir, data.FileName),
		Content: content,
		Package: packageName,
	}, nil
}

// camelCase converts a string to camelCase (same as in interface generator)
func (cg *ComposableGenerator) camelCase(s string) string {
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

// removeDuplicates removes duplicate strings from a slice
func (cg *ComposableGenerator) removeDuplicates(slice []string) []string {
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

// renderTemplate renders a template with the given data
func (cg *ComposableGenerator) renderTemplate(templateName string, data interface{}) (string, error) {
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

// extractBaseType extracts the base type from a TypeScript type string
// e.g., "ProductStatus | null" -> "ProductStatus", "string[]" -> "string"
func (cg *ComposableGenerator) extractBaseType(typeStr string) string {
	// Remove null union
	typeStr = strings.ReplaceAll(typeStr, " | null", "")
	typeStr = strings.ReplaceAll(typeStr, " | undefined", "")

	// Remove array brackets
	typeStr = strings.ReplaceAll(typeStr, "[]", "")

	// Trim whitespace
	return strings.TrimSpace(typeStr)
}

// needsImport checks if a type needs to be imported (not a primitive type)
func (cg *ComposableGenerator) needsImport(typeName string) bool {
	primitiveTypes := map[string]bool{
		"string":    true,
		"number":    true,
		"boolean":   true,
		"any":       true,
		"void":      true,
		"Date":      true,
		"unknown":   true,
		"never":     true,
		"object":    true,
	}

	return !primitiveTypes[typeName] && typeName != ""
}

// findTypeImportSource finds the import source for a given type name
func (cg *ComposableGenerator) findTypeImportSource(typeName string) string {
	// For now, assume all custom types come from interfaces
	// This could be enhanced to check the actual type definitions
	return "@/interfaces/main.interfaces"
}

// processTypeForNamespacing processes a TypeScript type string to add namespace prefixes
func (cg *ComposableGenerator) processTypeForNamespacing(typeStr string) string {
	// Handle union types like "ProductStatus | null"
	if strings.Contains(typeStr, " | ") {
		parts := strings.Split(typeStr, " | ")
		var processedParts []string
		for _, part := range parts {
			processedParts = append(processedParts, cg.processSimpleTypeForNamespacing(strings.TrimSpace(part)))
		}
		return strings.Join(processedParts, " | ")
	}

	return cg.processSimpleTypeForNamespacing(typeStr)
}

// processSimpleTypeForNamespacing processes a simple type (no unions) for namespacing
func (cg *ComposableGenerator) processSimpleTypeForNamespacing(typeStr string) string {
	// Remove array markers for processing
	isArray := strings.HasSuffix(typeStr, "[]")
	if isArray {
		typeStr = strings.TrimSuffix(typeStr, "[]")
	}

	// Skip primitive TypeScript types (including null, undefined)
	if typeStr == "null" || typeStr == "undefined" {
		// Re-add array markers if needed
		if isArray {
			typeStr += "[]"
		}
		return typeStr
	}

	// Check if this is a custom type that needs namespacing
	if cg.needsImport(typeStr) {
		// For now, assume it's from main package
		typeStr = "Main." + typeStr
	}

	// Re-add array markers
	if isArray {
		typeStr += "[]"
	}

	return typeStr
}
