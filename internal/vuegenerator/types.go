package vuegenerator

import "github.com/zanmato/gin-analyzer/internal/parser"

// GeneratorConfig holds configuration for the Vue generator
type GeneratorConfig struct {
	// Output directories
	BaseDir        string
	ComposablesDir string
	InterfacesDir  string

	// Import paths
	UtilsImportPath string
	BaseImportPath  string

	// Test mode flag for conditional template output
	IsTestMode bool

	// Strip prefix from route paths
	StripRoutePrefix string
}

// DefaultConfig returns a default configuration
func DefaultConfig() GeneratorConfig {
	return GeneratorConfig{
		BaseDir:         "generated",
		ComposablesDir:  "generated/composables",
		InterfacesDir:   "generated/interfaces",
		UtilsImportPath: "@/utils",
		BaseImportPath:  "@",
		IsTestMode:      false,
	}
}

// ComposableData represents data needed to generate a Vue composable
type ComposableData struct {
	// Basic info
	ComposableName string // e.g., "useApiUsersApi"
	InterfaceName  string // e.g., "ApiUsersApiInterface"
	FileName       string // e.g., "useApiUsersApi.ts"

	// Route grouping
	RouteGroups []string // e.g., ["api", "users"]

	// Routes that belong to this composable
	Routes []RouteData

	// Type imports needed
	TypeImports []TypeImport

	// Query parameter interfaces (inline)
	QueryParamInterfaces []InterfaceData

	// Generator configuration
	Config GeneratorConfig
}

// RouteData represents a route for template generation
type RouteData struct {
	// HTTP info
	Method string // GET, POST, etc.
	Path   string // /api/users/:id

	// Original route from parser
	Route *parser.Route

	// Method info for composable
	MethodName        string // getUserById
	MethodSignature   string // (id: string, queryParams?: GetUserQueryParams) => Promise<ApiResponse<User>>
	MethodImplementation string // apiRequest(loading, error, HttpMethod.GET, '/api/users/:id', { pathParams: { id }, queryParams })

	// Parameters
	PathParams  []ParamData
	QueryParams []ParamData
	RequestBody *TypeReference

	// Response
	Response *TypeReference
}

// ParamData represents a parameter in a route
type ParamData struct {
	Name     string // id, limit, etc.
	Type     string // string, number, etc.
	Optional bool   // whether parameter is optional
	Source   string // path, query, body
}

// TypeReference represents a reference to a type
type TypeReference struct {
	Name         string // User, CreateUserRequest, etc.
	IsArray      bool   // true for User[]
	IsOptional   bool   // true for User | null
	ImportSource string // './interfaces/user.interfaces'
	Package      string // user, product, etc.
}

// TypeImport represents an import statement for types
type TypeImport struct {
	Types           []string // ["User", "CreateUserRequest"] or empty for namespace import
	Source          string   // './interfaces/user.interfaces'
	ImportNamespace bool     // true to import entire namespace
	Namespace       string   // namespace name for namespace imports
}

// InterfaceData represents data needed to generate TypeScript interfaces
type InterfaceData struct {
	// Basic info
	Package     string // package name from Go
	FileName    string // user.interfaces.ts
	Imports     []TypeImport
	Interfaces  []InterfaceDefinition
	Enums       []EnumDefinition
	Namespace   string // TypeScript namespace name
}

// InterfaceDefinition represents a single TypeScript interface
type InterfaceDefinition struct {
	Name        string      // User
	Fields      []FieldData // interface fields
	IsAnonymous bool        // true for inline structs
	Comment     string      // optional comment
}

// FieldData represents a field in an interface
type FieldData struct {
	Name           string // id, name, etc.
	Type           string // Go type (kept for compatibility)
	TypescriptType string // Mapped TypeScript type (used in templates)
	Optional       bool   // true if field is optional
	IsArray        bool   // true for array types (deprecated - now included in TypescriptType)
	JsonName       string // name from json tag
	Comment        string // optional comment
	Package        string // package name for the type
}

// EnumDefinition represents a TypeScript enum
type EnumDefinition struct {
	Name    string          // ProductStatus
	Values  []EnumValue     // enum values
	Comment string          // optional comment
}

// EnumValue represents a single enum value
type EnumValue struct {
	Name    string      // ProductStatusActive
	Value   interface{} // 0, "active", etc.
	Comment string      // optional comment
}

// GenerationResult represents the result of the generation process
type GenerationResult struct {
	// Generated files
	ComposableFiles []GeneratedFile
	InterfaceFiles  []GeneratedFile
	UtilsFiles      []GeneratedFile

	// Metadata
	TotalRoutes     int
	TotalTypes      int
	GeneratedComposables int
	Errors          []error
}

// GeneratedFile represents a generated file
type GeneratedFile struct {
	Path    string // relative path
	Content string // file content
	Package string // Go package it was generated from
}