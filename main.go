package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/alecthomas/kong"
)

var CLI struct {
	RoutingFile   string   `kong:"arg,help='Path to routing file',type='existingfile'"`
	HandlerDirs   []string `kong:"arg,help='Directories containing handler files',type='existingdir'"`
}

type OpenAPISpec struct {
	OpenAPI string                 `json:"openapi"`
	Info    map[string]interface{} `json:"info"`
	Paths   map[string]PathItem    `json:"paths"`
	Components Components          `json:"components,omitempty"`
}

type PathItem struct {
	Get    *Operation `json:"get,omitempty"`
	Post   *Operation `json:"post,omitempty"`
	Put    *Operation `json:"put,omitempty"`
	Delete *Operation `json:"delete,omitempty"`
	Patch  *Operation `json:"patch,omitempty"`
	Head   *Operation `json:"head,omitempty"`
	Options *Operation `json:"options,omitempty"`
}

type Operation struct {
	Summary     string      `json:"summary,omitempty"`
	Parameters  []Parameter `json:"parameters,omitempty"`
	RequestBody *RequestBody `json:"requestBody,omitempty"`
	Responses   map[string]Response `json:"responses"`
}

type Parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required,omitempty"`
	Schema   Schema `json:"schema"`
}

type RequestBody struct {
	Content map[string]MediaType `json:"content"`
	Required bool               `json:"required,omitempty"`
}

type MediaType struct {
	Schema Schema `json:"schema"`
}

type Response struct {
	Description string `json:"description"`
}

type Components struct {
	Schemas map[string]Schema `json:"schemas,omitempty"`
}

type Schema struct {
	Type       string            `json:"type,omitempty"`
	Properties map[string]Schema `json:"properties,omitempty"`
	Required   []string          `json:"required,omitempty"`
	Items      *Schema           `json:"items,omitempty"`
	Ref        string            `json:"$ref,omitempty"`
}

type RouteInfo struct {
	Method      string
	Path        string
	Handler     string
	QueryParams []FieldInfo
	JSONBody    []FieldInfo
	FormBody    []FieldInfo
}

type RouteGroup struct {
	Variable string
	Prefix   string
	Parent   *RouteGroup
}

type FieldInfo struct {
	Name     string
	Type     string
	Tag      string
	Required bool
}

type HandlerFunction struct {
	Package string
	Name    string
	Func    *ast.FuncDecl
	File    string
}

func parseHandlerDirectory(dir string, handlerFunctions map[string]*HandlerFunction, handlerStructs map[string]*ast.StructType) error {
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		
		fset := token.NewFileSet()
		node, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %v", path, err)
		}
		
		packageName := node.Name.Name
		
		// Collect all function declarations
		ast.Inspect(node, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok {
				key := packageName + "." + fn.Name.Name
				handlerFunctions[key] = &HandlerFunction{
					Package: packageName,
					Name:    fn.Name.Name,
					Func:    fn,
					File:    path,
				}
			}
			return true
		})
		
		// Collect struct definitions
		ast.Inspect(node, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok {
				if s, ok := ts.Type.(*ast.StructType); ok {
					key := packageName + "." + ts.Name.Name
					handlerStructs[key] = s
				}
			}
			return true
		})
		
		return nil
	})
}

func main() {
	kong.Parse(&CLI)

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, CLI.RoutingFile, nil, parser.ParseComments)
	if err != nil {
		log.Fatal(err)
	}

	// Find all function declarations
	functions := make(map[string]*ast.FuncDecl)
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			functions[fn.Name.Name] = fn
		}
		return true
	})

	// Find all struct declarations
	structs := make(map[string]*ast.StructType)
	ast.Inspect(node, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok {
			if s, ok := ts.Type.(*ast.StructType); ok {
				structs[ts.Name.Name] = s
			}
		}
		return true
	})

	// Parse handler directories to find all handler functions
	handlerFunctions := make(map[string]*HandlerFunction)
	handlerStructs := make(map[string]*ast.StructType)
	
	for _, dir := range CLI.HandlerDirs {
		if err := parseHandlerDirectory(dir, handlerFunctions, handlerStructs); err != nil {
			log.Printf("Warning: failed to parse handler directory %s: %v", dir, err)
		}
	}

	// Collect route information
	var routes []RouteInfo

	// Find functions that return a *gin.Engine
	var routerFuncs []*ast.FuncDecl
	for _, fn := range functions {
		if fn.Type.Results != nil && len(fn.Type.Results.List) == 1 {
			if star, ok := fn.Type.Results.List[0].Type.(*ast.StarExpr); ok {
				if sel, ok := star.X.(*ast.SelectorExpr); ok {
					if sel.X.(*ast.Ident).Name == "gin" && sel.Sel.Name == "Engine" {
						routerFuncs = append(routerFuncs, fn)
					}
				}
			}
		}
	}

	httpMethods := map[string]bool{
		"GET":     true,
		"POST":    true,
		"PUT":     true,
		"DELETE":  true,
		"PATCH":   true,
		"HEAD":    true,
		"OPTIONS": true,
	}

	for _, fn := range routerFuncs {
		var routerVar *ast.Ident
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if routerVar != nil {
				return false
			}
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) != 1 || len(n.Rhs) != 1 {
					return true
				}
				call, ok := n.Rhs[0].(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if s, ok := sel.X.(*ast.Ident); ok && s.Name == "gin" && (sel.Sel.Name == "Default" || sel.Sel.Name == "New") {
					if ident, ok := n.Lhs[0].(*ast.Ident); ok {
						routerVar = ident
						return false
					}
				}
			}
			return true
		})

		if routerVar == nil {
			continue
		}

		// Track route groups and routes
		routeGroups := make(map[string]*RouteGroup)
		routeGroups[routerVar.Name] = &RouteGroup{Variable: routerVar.Name, Prefix: "", Parent: nil}

		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				// Look for route group assignments: ag := router.Group("/api")
				if len(node.Lhs) == 1 && len(node.Rhs) == 1 {
					if ident, ok := node.Lhs[0].(*ast.Ident); ok {
						if call, ok := node.Rhs[0].(*ast.CallExpr); ok {
							if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
								if parentIdent, ok := sel.X.(*ast.Ident); ok {
									if sel.Sel.Name == "Group" && len(call.Args) > 0 {
										if parent, exists := routeGroups[parentIdent.Name]; exists {
											if pathLit, ok := call.Args[0].(*ast.BasicLit); ok {
												groupPrefix := strings.Trim(pathLit.Value, `"`)
												fullPrefix := parent.Prefix + groupPrefix
												routeGroups[ident.Name] = &RouteGroup{
													Variable: ident.Name,
													Prefix:   fullPrefix,
													Parent:   parent,
												}
											}
										}
									}
								}
							}
						}
					}
				}
			case *ast.CallExpr:
				// Look for HTTP method calls
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
					if ident, ok := sel.X.(*ast.Ident); ok {
						if group, exists := routeGroups[ident.Name]; exists {
							if httpMethods[sel.Sel.Name] && len(node.Args) > 1 {
								if pathLit, ok := node.Args[0].(*ast.BasicLit); ok {
									relativePath := strings.Trim(pathLit.Value, `"`)
									fullPath := group.Prefix + relativePath
									route := RouteInfo{
										Method: sel.Sel.Name,
										Path:   fullPath,
									}
									analyzeHandler(node.Args[1], functions, structs, handlerFunctions, handlerStructs, &route)
									routes = append(routes, route)
								}
							}
						}
					}
				}
			}
			return true
		})
	}

	// Generate OpenAPI spec
	spec := generateOpenAPISpec(routes, structs)
	output, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(output))
}

func generateOpenAPISpec(routes []RouteInfo, structs map[string]*ast.StructType) OpenAPISpec {
	spec := OpenAPISpec{
		OpenAPI: "3.0.3",
		Info: map[string]interface{}{
			"title":   "Generated API",
			"version": "1.0.0",
		},
		Paths:      make(map[string]PathItem),
		Components: Components{Schemas: make(map[string]Schema)},
	}
	
	for _, route := range routes {
		pathItem := spec.Paths[route.Path]
		operation := &Operation{
			Summary:   fmt.Sprintf("%s %s", route.Method, route.Path),
			Responses: map[string]Response{"200": {Description: "Success"}},
		}
		
		// Add query parameters
		for _, param := range route.QueryParams {
			jsonTag := extractJSONTag(param.Tag)
			formTag := extractFormTag(param.Tag)
			paramName := param.Name
			if formTag != "" {
				paramName = formTag
			} else if jsonTag != "" {
				paramName = jsonTag
			}
			
			operation.Parameters = append(operation.Parameters, Parameter{
				Name:     paramName,
				In:       "query",
				Required: param.Required,
				Schema:   mapGoTypeToSchema(param.Type),
			})
		}
		
		// Add request body for JSON/form data
		if len(route.JSONBody) > 0 {
			schema := Schema{
				Type:       "object",
				Properties: make(map[string]Schema),
				Required:   []string{},
			}
			
			for _, field := range route.JSONBody {
				jsonTag := extractJSONTag(field.Tag)
				propName := field.Name
				if jsonTag != "" {
					propName = jsonTag
				}
				
				schema.Properties[propName] = mapGoTypeToSchema(field.Type)
				if field.Required {
					schema.Required = append(schema.Required, propName)
				}
			}
			
			operation.RequestBody = &RequestBody{
				Content: map[string]MediaType{
					"application/json": {Schema: schema},
				},
				Required: len(schema.Required) > 0,
			}
		}
		
		// Set operation for the HTTP method
		switch strings.ToUpper(route.Method) {
		case "GET":
			pathItem.Get = operation
		case "POST":
			pathItem.Post = operation
		case "PUT":
			pathItem.Put = operation
		case "DELETE":
			pathItem.Delete = operation
		case "PATCH":
			pathItem.Patch = operation
		case "HEAD":
			pathItem.Head = operation
		case "OPTIONS":
			pathItem.Options = operation
		}
		
		spec.Paths[route.Path] = pathItem
	}
	
	return spec
}

func extractJSONTag(tag string) string {
	return extractTag(tag, "json")
}

func extractFormTag(tag string) string {
	return extractTag(tag, "form")
}

func extractTag(tag, key string) string {
	if tag == "" {
		return ""
	}
	
	// Parse struct tag
	structTag := reflect.StructTag(tag)
	value := structTag.Get(key)
	if value == "" {
		return ""
	}
	
	// Remove omitempty and other options
	parts := strings.Split(value, ",")
	if len(parts) > 0 && parts[0] != "-" {
		return parts[0]
	}
	
	return ""
}

func mapGoTypeToSchema(goType string) Schema {
	// Remove pointer indicators
	goType = strings.TrimPrefix(goType, "*")
	
	switch goType {
	case "string":
		return Schema{Type: "string"}
	case "int", "int8", "int16", "int32", "int64":
		return Schema{Type: "integer"}
	case "uint", "uint8", "uint16", "uint32", "uint64":
		return Schema{Type: "integer"}
	case "float32", "float64":
		return Schema{Type: "number"}
	case "bool":
		return Schema{Type: "boolean"}
	case "time.Time":
		return Schema{Type: "string"}
	default:
		if strings.HasPrefix(goType, "[]") {
			elementType := strings.TrimPrefix(goType, "[]")
			return Schema{
				Type:  "array",
				Items: &[]Schema{mapGoTypeToSchema(elementType)}[0],
			}
		}
		return Schema{Type: "object"}
	}
}

func extractStructFields(structType *ast.StructType) []FieldInfo {
	var fields []FieldInfo
	
	for _, field := range structType.Fields.List {
		for _, name := range field.Names {
			fieldInfo := FieldInfo{
				Name: name.Name,
				Type: getTypeString(field.Type),
			}
			
			if field.Tag != nil {
				fieldInfo.Tag = strings.Trim(field.Tag.Value, "`")
				fieldInfo.Required = !strings.Contains(fieldInfo.Tag, "omitempty")
			}
			
			fields = append(fields, fieldInfo)
		}
	}
	
	return fields
}

func getTypeString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + getTypeString(t.X)
	case *ast.ArrayType:
		return "[]" + getTypeString(t.Elt)
	case *ast.SelectorExpr:
		return getTypeString(t.X) + "." + t.Sel.Name
	case *ast.MapType:
		return "map[" + getTypeString(t.Key) + "]" + getTypeString(t.Value)
	default:
		return "interface{}"
	}
}

func analyzeHandler(arg ast.Expr, functions map[string]*ast.FuncDecl, structs map[string]*ast.StructType, handlerFunctions map[string]*HandlerFunction, handlerStructs map[string]*ast.StructType, route *RouteInfo) {
	var handlerBody *ast.BlockStmt
	var handlerName string
	
	switch h := arg.(type) {
	case *ast.Ident:
		handlerName = h.Name
		if fn, ok := functions[h.Name]; ok {
			handlerBody = fn.Body
		}
	case *ast.FuncLit:
		handlerName = "anonymous"
		handlerBody = h.Body
	case *ast.SelectorExpr:
		// Handle external handler references like contact.Create
		if x, ok := h.X.(*ast.Ident); ok {
			handlerName = x.Name + "." + h.Sel.Name
			route.Handler = handlerName
			
			// Look up the handler in our parsed handler functions
			if handler, exists := handlerFunctions[handlerName]; exists {
				handlerBody = handler.Func.Body
			}
		}
	}
	
	route.Handler = handlerName

	if handlerBody == nil {
		return
	}

	// Collect inline struct definitions
	inlineStructs := make(map[string]*ast.StructType)
	ast.Inspect(handlerBody, func(n ast.Node) bool {
		if genDecl, ok := n.(*ast.GenDecl); ok && genDecl.Tok == token.VAR {
			for _, spec := range genDecl.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for i, name := range vs.Names {
						if vs.Type != nil {
							if structType, ok := vs.Type.(*ast.StructType); ok {
								inlineStructs[name.Name] = structType
							}
						} else if i < len(vs.Values) {
							if compLit, ok := vs.Values[i].(*ast.CompositeLit); ok {
								if structType, ok := compLit.Type.(*ast.StructType); ok {
									inlineStructs[name.Name] = structType
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	// Find bind method calls
	ast.Inspect(handlerBody, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				bindMethods := map[string]string{
					"Bind":            "json",
					"BindJSON":        "json", 
					"BindQuery":       "query",
					"BindHeader":      "header",
					"BindUri":         "path",
					"BindYAML":        "json",
					"BindXML":         "json",
					"ShouldBind":      "json",
					"ShouldBindJSON":  "json",
					"ShouldBindQuery": "query",
					"ShouldBindHeader": "header",
					"ShouldBindUri":   "path",
					"ShouldBindYAML":  "json",
					"ShouldBindXML":   "json",
				}
				if bindType, exists := bindMethods[sel.Sel.Name]; exists {
					if len(call.Args) > 0 {
						if unary, ok := call.Args[0].(*ast.UnaryExpr); ok && unary.Op == token.AND {
							if ident, ok := unary.X.(*ast.Ident); ok {
								var structType *ast.StructType
								// Check inline structs first
								if st, exists := inlineStructs[ident.Name]; exists {
									structType = st
								} else {
									// Check named structs
									for name, st := range structs {
										if name == ident.Name {
											structType = st
											break
										}
									}
									// Check handler structs
									if structType == nil {
										for name, st := range handlerStructs {
											if strings.HasSuffix(name, "."+ident.Name) {
												structType = st
												break
											}
										}
									}
								}
								
								if structType != nil {
									fields := extractStructFields(structType)
									switch bindType {
									case "json":
										route.JSONBody = append(route.JSONBody, fields...)
									case "query":
										route.QueryParams = append(route.QueryParams, fields...)
									case "form":
										route.FormBody = append(route.FormBody, fields...)
									}
								}
							}
						}
					}
				}
			}
		}
		return true
	})
}