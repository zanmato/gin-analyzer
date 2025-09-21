package parser

import "go/ast"

// ResponseType represents a parsed response type with all metadata needed for TypeScript generation
type ResponseType struct {
	// Name is the struct name (e.g., "Product", "ProductIndexQueryParams")
	Name string

	// Anonymous indicates if this is an anonymous struct
	Anonymous bool

	// Package is the package name where the type is defined
	Package string

	// Fields contains all struct fields with their metadata
	Fields []FieldInfo

	// IsArray indicates if the response is an array of this type
	IsArray bool

	// IsEnum indicates if this is an enum type (const block with iota)
	IsEnum bool

	// EnumValues contains the enum values if IsEnum is true
	EnumValues []EnumValue

	// StructType contains the raw AST struct type for further analysis
	StructType *ast.StructType
}

// FieldInfo represents a single field in a struct
type FieldInfo struct {
	// Name is the field name
	Name string

	// Type is the Go type as a string
	Type string

	// TypescriptType is the mapped TypeScript type
	TypescriptType string

	// Tag contains the struct tag (e.g., `json:"name" form:"name"`)
	Tag string

	// JsonName is the name from the json tag, defaults to field name
	JsonName string

	// FormName is the name from the form tag
	FormName string

	// Required indicates if the field is required (no omitempty)
	Required bool

	// IsPointer indicates if the field is a pointer (*Type)
	IsPointer bool

	// IsArray indicates if the field is an array/slice
	IsArray bool

	// IsEnum indicates if the field type is an enum
	IsEnum bool

	// NestedType contains nested type information for complex types
	NestedType *ResponseType
}

// EnumValue represents a single enum value
type EnumValue struct {
	Name  string
	Value interface{}
}

// Route represents a single HTTP route with all its metadata
type Route struct {
	// HTTP method (GET, POST, PUT, DELETE, etc.)
	Method string

	// Full path including route group prefixes (e.g., "/api/v1/posts")
	Path string

	// Route group hierarchy (e.g., ["api", "v1"])
	RouteGroups []string

	// Handler name (e.g., "PostHandler" or "anonymous")
	Handler string

	// Package where the handler is defined
	HandlerPackage string

	// Request types
	QueryParams  *ResponseType
	RequestBody  *ResponseType
	PathParams   *ResponseType

	// Response type
	Response *ResponseType

	// Raw handler function for further analysis
	HandlerFunc *HandlerFunction
}

// RouteGroup represents a gin route group
type RouteGroup struct {
	// Variable name in the code (e.g., "api", "v1")
	Variable string

	// URL prefix (e.g., "/api", "/v1")
	Prefix string

	// Parent route group (for nested groups)
	Parent *RouteGroup

	// Full prefix path including parents (e.g., "/api/v1")
	FullPrefix string
}

// HandlerFunction represents a parsed handler function
type HandlerFunction struct {
	// Package where the function is defined
	Package string

	// Function name
	Name string

	// AST function declaration
	Func *ast.FuncDecl

	// File path where the function is defined
	File string

	// Whether this is an anonymous function
	Anonymous bool
}

// ProjectParseResult contains the complete project parsing result
type ProjectParseResult struct {
	// All routes found in the project
	Routes []Route

	// All response types found across the project
	ResponseTypes []ResponseType

	// All route groups found
	RouteGroups map[string]*RouteGroup

	// All handler functions found in the project
	HandlerFunctions map[string]*HandlerFunction
	
	// Referenced types (for vuegenerator to filter out unreferenced types)
	ReferencedTypes map[string]bool
}

// ParseResult contains the result of parsing a single file
type ParseResult struct {
	// ResponseTypes contains all response types found in the handler
	ResponseTypes []ResponseType

	// QueryParamTypes contains types used for query parameters
	QueryParamTypes []ResponseType

	// RequestBodyTypes contains types used for request bodies
	RequestBodyTypes []ResponseType
}