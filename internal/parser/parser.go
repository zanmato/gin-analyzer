package parser

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// Parser handles parsing Go source files to extract response types
type Parser struct {
	fileSet *token.FileSet
	pkg     *ast.Package
	file    *ast.File

	// Maps for quick lookups
	structs     map[string]*ast.StructType
	enums       map[string][]EnumValue
	functions   map[string]*ast.FuncDecl
	packageName string
}

// NewParser creates a new parser instance
func NewParser() *Parser {
	return &Parser{
		fileSet:   token.NewFileSet(),
		structs:   make(map[string]*ast.StructType),
		enums:     make(map[string][]EnumValue),
		functions: make(map[string]*ast.FuncDecl),
	}
}

// ParseFile parses a Go source file and extracts response types
func (p *Parser) ParseFile(filePath string) (*ParseResult, error) {
	var err error
	p.file, err = parser.ParseFile(p.fileSet, filePath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse file %s: %w", filePath, err)
	}

	p.packageName = p.file.Name.Name

	// First pass: collect all structs, enums, and functions
	if err := p.collectTypes(); err != nil {
		return nil, fmt.Errorf("failed to collect types: %w", err)
	}

	// Second pass: analyze handlers and extract response types
	result, err := p.analyzeHandlers()
	if err != nil {
		return nil, fmt.Errorf("failed to analyze handlers: %w", err)
	}

	return result, nil
}

// collectTypes collects all type definitions from the AST
func (p *Parser) collectTypes() error {
	ast.Inspect(p.file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GenDecl:
			// Handle type declarations and const blocks
			if node.Tok == token.TYPE {
				for _, spec := range node.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						if structType, ok := ts.Type.(*ast.StructType); ok {
							p.structs[ts.Name.Name] = structType
						}
					}
				}
			} else if node.Tok == token.CONST {
				// Handle enum-like const blocks
				p.parseEnumBlock(node)
			}
		case *ast.FuncDecl:
			// Collect all function declarations
			if node.Name != nil {
				p.functions[node.Name.Name] = node
			}
		}
		return true
	})
	return nil
}

// parseEnumBlock parses const blocks that look like enums
func (p *Parser) parseEnumBlock(genDecl *ast.GenDecl) {
	if len(genDecl.Specs) == 0 {
		return
	}

	// Look for patterns like:
	// const (
	//     ProductStatusActive ProductStatus = iota
	//     ProductStatusInactive
	// )
	var enumType string
	var enumValues []EnumValue

	for i, spec := range genDecl.Specs {
		if vs, ok := spec.(*ast.ValueSpec); ok {
			for _, name := range vs.Names {
				if vs.Type != nil {
					// First constant with explicit type
					if ident, ok := vs.Type.(*ast.Ident); ok {
						enumType = ident.Name
					}
				}

				if enumType != "" {
					enumValues = append(enumValues, EnumValue{
						Name:  name.Name,
						Value: i, // Use index as value for all enum types
					})
				}
			}
		}
	}

	// Include any custom type that has constants defined
	if enumType != "" && len(enumValues) > 0 {
		p.enums[enumType] = enumValues
	}
}

// analyzeHandlers analyzes all handler functions and extracts response types
func (p *Parser) analyzeHandlers() (*ParseResult, error) {
	result := &ParseResult{
		ResponseTypes:    []ResponseType{},
		QueryParamTypes:  []ResponseType{},
		RequestBodyTypes: []ResponseType{},
	}

	// Look for functions that take *gin.Context as parameter (handler functions)
	for _, fn := range p.functions {
		fmt.Printf("Checking function: %s\n", fn.Name.Name)
		if p.isGinHandler(fn) {
			fmt.Printf("  -> Detected as gin handler\n")
			if err := p.analyzeHandler(fn, result); err != nil {
				return nil, fmt.Errorf("failed to analyze handler %s: %w", fn.Name.Name, err)
			}
		} else if p.isHandlerFactory(fn) {
			fmt.Printf("  -> Detected as handler factory\n")
			// Handle functions that return gin.HandlerFunc
			if err := p.analyzeHandlerFactory(fn, result); err != nil {
				return nil, fmt.Errorf("failed to analyze handler factory %s: %w", fn.Name.Name, err)
			}
		} else {
			fmt.Printf("  -> Not a handler or factory\n")
		}
	}

	// Add all struct definitions as potential interfaces
	for structName, structType := range p.structs {
		responseType := &ResponseType{
			Name:       structName,
			Anonymous:  false,
			Package:    p.packageName,
			Fields:     p.extractStructFields(structType),
			StructType: structType,
		}
		result.ResponseTypes = append(result.ResponseTypes, *responseType)
	}

	return result, nil
}

// isGinHandler checks if a function is a Gin handler (takes *gin.Context)
func (p *Parser) isGinHandler(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
		return false
	}

	for _, param := range fn.Type.Params.List {
		if starExpr, ok := param.Type.(*ast.StarExpr); ok {
			if selExpr, ok := starExpr.X.(*ast.SelectorExpr); ok {
				if x, ok := selExpr.X.(*ast.Ident); ok {
					return x.Name == "gin" && selExpr.Sel.Name == "Context"
				}
			}
		}
	}
	return false
}

// isHandlerFactory checks if a function returns gin.HandlerFunc
func (p *Parser) isHandlerFactory(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
		return false
	}

	for _, result := range fn.Type.Results.List {
		if selExpr, ok := result.Type.(*ast.SelectorExpr); ok {
			if x, ok := selExpr.X.(*ast.Ident); ok {
				return x.Name == "gin" && selExpr.Sel.Name == "HandlerFunc"
			}
		}
	}
	return false
}

// analyzeHandlerFactory analyzes a function that returns gin.HandlerFunc
func (p *Parser) analyzeHandlerFactory(fn *ast.FuncDecl, result *ParseResult) error {
	fmt.Printf("Analyzing handler factory: %s\n", fn.Name.Name)
	if fn.Body == nil {
		fmt.Printf("  -> No body found\n")
		return nil
	}

	// Look for return statements that contain function literals
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if ret, ok := n.(*ast.ReturnStmt); ok {
			fmt.Printf("  -> Found return statement with %d results\n", len(ret.Results))
			for i, expr := range ret.Results {
				fmt.Printf("    -> Result %d: %T\n", i, expr)
				if funcLit, ok := expr.(*ast.FuncLit); ok {
					fmt.Printf("    -> Found function literal\n")
					// Check if this function literal takes *gin.Context
					if p.isFuncLitGinHandler(funcLit) {
						fmt.Printf("    -> Function literal is gin handler\n")
						// Analyze this function literal as a handler
						p.analyzeHandlerFuncLit(funcLit, fn.Name.Name, result)
						found = true
					} else {
						fmt.Printf("    -> Function literal is NOT gin handler\n")
					}
				}
			}
		}
		return true
	})

	if !found {
		fmt.Printf("  -> No gin handler function literal found\n")
	}

	return nil
}

// isFuncLitGinHandler checks if a function literal takes *gin.Context
func (p *Parser) isFuncLitGinHandler(funcLit *ast.FuncLit) bool {
	if funcLit.Type.Params == nil || len(funcLit.Type.Params.List) == 0 {
		return false
	}

	for _, param := range funcLit.Type.Params.List {
		if starExpr, ok := param.Type.(*ast.StarExpr); ok {
			if selExpr, ok := starExpr.X.(*ast.SelectorExpr); ok {
				if x, ok := selExpr.X.(*ast.Ident); ok {
					return x.Name == "gin" && selExpr.Sel.Name == "Context"
				}
			}
		}
	}
	return false
}

// analyzeHandlerFuncLit analyzes a function literal that represents a gin handler
func (p *Parser) analyzeHandlerFuncLit(funcLit *ast.FuncLit, factoryName string, result *ParseResult) {
	fmt.Printf("Analyzing handler function literal from factory: %s\n", factoryName)
	if funcLit.Body == nil {
		fmt.Printf("  -> No body found in function literal\n")
		return
	}

	// Collect inline struct definitions within the handler
	inlineStructs := p.collectInlineStructsFromStmt(funcLit.Body)
	fmt.Printf("  -> Found %d inline structs\n", len(inlineStructs))

	// Analyze JSON response calls with the factory name as handler name
	beforeResponses := len(result.ResponseTypes)
	p.analyzeResponseCallsWithHandler(funcLit.Body, inlineStructs, result, factoryName)
	afterResponses := len(result.ResponseTypes)
	fmt.Printf("  -> Response calls analysis: %d -> %d types\n", beforeResponses, afterResponses)

	// Analyze binding calls for query params and request bodies
	beforeBindings := len(result.QueryParamTypes)
	p.analyzeBindingCallsWithHandler(funcLit.Body, inlineStructs, result, factoryName)
	afterBindings := len(result.QueryParamTypes)
	fmt.Printf("  -> Binding calls analysis: %d -> %d types\n", beforeBindings, afterBindings)

	// Collect nested anonymous structs from inline structs
	for name, structType := range inlineStructs {
		p.collectNestedAnonymousStructs(structType, result, strings.Title(name), 0)
	}
}

// collectInlineStructsFromStmt collects inline struct definitions from a statement block
func (p *Parser) collectInlineStructsFromStmt(body *ast.BlockStmt) map[string]*ast.StructType {
	inlineStructs := make(map[string]*ast.StructType)

	ast.Inspect(body, func(n ast.Node) bool {
		if assignStmt, ok := n.(*ast.AssignStmt); ok {
			for i, lhs := range assignStmt.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok && i < len(assignStmt.Rhs) {
					if compLit, ok := assignStmt.Rhs[i].(*ast.CompositeLit); ok {
						if structType, ok := compLit.Type.(*ast.StructType); ok {
							inlineStructs[ident.Name] = structType
						}
					}
				}
			}
		}

		if varSpec, ok := n.(*ast.ValueSpec); ok {
			for i, name := range varSpec.Names {
				// Check for composite literal values: var x = struct{}{}
				if i < len(varSpec.Values) {
					if compLit, ok := varSpec.Values[i].(*ast.CompositeLit); ok {
						if structType, ok := compLit.Type.(*ast.StructType); ok {
							inlineStructs[name.Name] = structType
						}
					}
				}
				// Check for struct type declarations: var x struct{}
				if varSpec.Type != nil {
					if structType, ok := varSpec.Type.(*ast.StructType); ok {
						inlineStructs[name.Name] = structType
					}
				}
			}
		}

		return true
	})

	return inlineStructs
}

// analyzeHandler analyzes a single handler function
func (p *Parser) analyzeHandler(fn *ast.FuncDecl, result *ParseResult) error {
	if fn.Body == nil {
		return nil
	}

	// Collect inline struct definitions within the handler
	inlineStructs := p.collectInlineStructs(fn.Body)

	// Analyze JSON response calls with handler name
	handlerName := ""
	if fn.Name != nil {
		handlerName = fn.Name.Name
	}
	p.analyzeResponseCallsWithHandler(fn.Body, inlineStructs, result, handlerName)

	// Analyze binding calls for query params and request bodies
	p.analyzeBindingCalls(fn.Body, inlineStructs, result)

	// Collect nested anonymous structs from inline structs
	for name, structType := range inlineStructs {
		p.collectNestedAnonymousStructs(structType, result, strings.Title(name), 0)
	}

	return nil
}

// collectInlineStructs collects struct definitions within a function body
func (p *Parser) collectInlineStructs(body *ast.BlockStmt) map[string]*ast.StructType {
	inlineStructs := make(map[string]*ast.StructType)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			// Handle: q := struct { ... }{}
			for i, lhs := range node.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok && i < len(node.Rhs) {
					if compLit, ok := node.Rhs[i].(*ast.CompositeLit); ok {
						if structType, ok := compLit.Type.(*ast.StructType); ok {
							inlineStructs[ident.Name] = structType
						}
					}
				}
			}
		case *ast.GenDecl:
			// Handle: var q struct { ... }
			if node.Tok == token.VAR {
				for _, spec := range node.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, name := range vs.Names {
							if vs.Type != nil {
								if structType, ok := vs.Type.(*ast.StructType); ok {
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

	return inlineStructs
}

// analyzeResponseCalls analyzes c.JSON() calls to extract response types
func (p *Parser) analyzeResponseCalls(body *ast.BlockStmt, inlineStructs map[string]*ast.StructType, result *ParseResult) {
	p.analyzeResponseCallsWithHandler(body, inlineStructs, result, "")
}

// analyzeResponseCallsWithHandler analyzes c.JSON() calls with handler name context
func (p *Parser) analyzeResponseCallsWithHandler(body *ast.BlockStmt, inlineStructs map[string]*ast.StructType, result *ParseResult, handlerName string) {
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "JSON" && len(call.Args) >= 2 {
					// c.JSON(statusCode, responseData)
					responseArg := call.Args[1]
					respType := p.extractResponseTypeWithHandler(responseArg, inlineStructs, handlerName)
					if respType != nil {
						result.ResponseTypes = append(result.ResponseTypes, *respType)
					}
				}
			}
		}
		return true
	})
}

// analyzeBindingCalls analyzes binding calls to extract query param and request body types
func (p *Parser) analyzeBindingCalls(body *ast.BlockStmt, inlineStructs map[string]*ast.StructType, result *ParseResult) {
	p.analyzeBindingCallsWithHandler(body, inlineStructs, result, "")
}

// analyzeBindingCallsWithHandler analyzes binding calls with handler name context
func (p *Parser) analyzeBindingCallsWithHandler(body *ast.BlockStmt, inlineStructs map[string]*ast.StructType, result *ParseResult, handlerName string) {
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				bindMethods := map[string]string{
					"Bind":             "json",
					"BindJSON":         "json",
					"BindQuery":        "query",
					"ShouldBind":       "json",
					"ShouldBindJSON":   "json",
					"ShouldBindQuery":  "query",
				}

				if bindType, exists := bindMethods[sel.Sel.Name]; exists && len(call.Args) > 0 {
					if unary, ok := call.Args[0].(*ast.UnaryExpr); ok && unary.Op == token.AND {
						if ident, ok := unary.X.(*ast.Ident); ok {
							respType := p.extractBindingTypeWithContext(ident.Name, inlineStructs, handlerName)
							if respType != nil {
								switch bindType {
								case "query":
									result.QueryParamTypes = append(result.QueryParamTypes, *respType)
								case "json":
									result.RequestBodyTypes = append(result.RequestBodyTypes, *respType)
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

// extractResponseType extracts a ResponseType from a response argument
func (p *Parser) extractResponseType(expr ast.Expr, inlineStructs map[string]*ast.StructType) *ResponseType {
	switch e := expr.(type) {
	case *ast.Ident:
		// Direct variable reference: c.JSON(200, user)
		return p.extractFromIdent(e.Name, inlineStructs)

	case *ast.CompositeLit:
		// Handle array/slice literals: c.JSON(200, []Product{})
		if arrayType, ok := e.Type.(*ast.ArrayType); ok {
			if ident, ok := arrayType.Elt.(*ast.Ident); ok {
				elementType := p.extractFromTypeName(ident.Name)
				if elementType != nil {
					elementType.IsArray = true
					return elementType
				}
			}
		}

		// Handle gin.H composite literal: c.JSON(200, gin.H{"key": "value"})
		if sel, ok := e.Type.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "gin" && sel.Sel.Name == "H" {
				return &ResponseType{
					Name:      "gin.H",
					Anonymous: true,
					Package:   "gin",
					Fields:    []FieldInfo{}, // gin.H is map[string]interface{}
				}
			}
		}

		// Handle struct literals: c.JSON(200, Product{})
		if ident, ok := e.Type.(*ast.Ident); ok {
			return p.extractFromTypeName(ident.Name)
		}

		// Anonymous struct literal: c.JSON(200, struct{ ID string }{})
		if structType, ok := e.Type.(*ast.StructType); ok {
			return &ResponseType{
				Name:       "anonymous",
				Anonymous:  true,
				Package:    p.packageName,
				Fields:     p.extractStructFields(structType),
				StructType: structType,
			}
		}

	case *ast.IndexExpr:
		// Handle gin.H: c.JSON(200, gin.H{"key": "value"})
		if sel, ok := e.X.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "gin" && sel.Sel.Name == "H" {
				return &ResponseType{
					Name:      "gin.H",
					Anonymous: true,
					Package:   "gin",
					Fields:    []FieldInfo{}, // gin.H is map[string]interface{}
				}
			}
		}

	}

	return nil
}

// extractResponseTypeWithHandler extracts a ResponseType from a response argument with handler name context
func (p *Parser) extractResponseTypeWithHandler(expr ast.Expr, inlineStructs map[string]*ast.StructType, handlerName string) *ResponseType {
	respType := p.extractResponseType(expr, inlineStructs)
	if respType == nil {
		return nil
	}


	// If it's gin.H, rename it to HandlerName + Response
	if respType.Name == "gin.H" && handlerName != "" {
		// Generate proper response type name from handler name
		// Strip package prefix from handler name if present
		handlerNameWithoutPackage := handlerName
		if dotIndex := strings.LastIndex(handlerName, "."); dotIndex != -1 {
			handlerNameWithoutPackage = handlerName[dotIndex+1:]
		}

		responseName := handlerNameWithoutPackage + "Response"
		if handlerNameWithoutPackage == "anonymous" {
			// For anonymous handlers, we can't generate a good name
			responseName = "AnonymousResponse"
		}

		return &ResponseType{
			Name:      responseName,
			Anonymous: true,
			Package:   p.packageName,
			Fields:    p.extractGinHFields(expr), // Extract fields from gin.H literal
		}
	}

	// If it's an anonymous struct with a variable name (single letter or short name),
	// rename it to HandlerName + Response
	if respType.Anonymous && handlerName != "" && isVariableName(respType.Name) {
		// Generate proper response type name from handler name
		// Strip package prefix from handler name if present
		handlerNameWithoutPackage := handlerName
		if dotIndex := strings.LastIndex(handlerName, "."); dotIndex != -1 {
			handlerNameWithoutPackage = handlerName[dotIndex+1:]
		}

		responseName := handlerNameWithoutPackage + "Response"
		if handlerNameWithoutPackage == "anonymous" {
			// For anonymous handlers, we can't generate a good name
			responseName = "AnonymousResponse"
		}

		// Create a new ResponseType with the better name
		return &ResponseType{
			Name:       responseName,
			Anonymous:  true,
			Package:    respType.Package,
			Fields:     respType.Fields,
			StructType: respType.StructType,
		}
	}

	// If it's an anonymous struct but doesn't have a variable-like name (like "response"),
	// and we have a handler name, we should still rename it to HandlerName + Response
	if respType.Anonymous && handlerName != "" && respType.Name == "response" {
		// Generate proper response type name from handler name
		// Strip package prefix from handler name if present
		handlerNameWithoutPackage := handlerName
		if dotIndex := strings.LastIndex(handlerName, "."); dotIndex != -1 {
			handlerNameWithoutPackage = handlerName[dotIndex+1:]
		}

		responseName := handlerNameWithoutPackage + "Response"
		// Create a new ResponseType with the better name
		return &ResponseType{
			Name:       responseName,
			Anonymous:  true,
			Package:    respType.Package,
			Fields:     respType.Fields,
			StructType: respType.StructType,
		}
	}

	return respType
}

// isVariableName checks if a name looks like a variable name rather than a type name
// Returns true for single letters (a, d, u, etc.) or common short variable names
func isVariableName(name string) bool {
	// Single letter names are almost always variable names
	if len(name) == 1 {
		return true
	}

	// Common short variable names used in Go
	commonVarNames := map[string]bool{
		"req":  true,
		"resp": true,
		"res":  true,
		"data": true,
		"obj":  true,
		"item": true,
		"val":  true,
		"tmp":  true,
		"ctx":  true,
		"cfg":  true,
		"db":   true,
		"tx":   true,
		"ch":   true,
		"wg":   true,
		"mu":   true,
		"err":  true,
	}

	// Check if it's a common variable name
	if commonVarNames[strings.ToLower(name)] {
		return true
	}

	// Check if it looks like a variable name pattern (all lowercase, short)
	if len(name) <= 3 && strings.ToLower(name) == name {
		return true
	}

	return false
}

// extractGinHFields extracts fields from gin.H composite literal
func (p *Parser) extractGinHFields(expr ast.Expr) []FieldInfo {
	var fields []FieldInfo

	if compLit, ok := expr.(*ast.CompositeLit); ok {
		for _, elt := range compLit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.BasicLit); ok && key.Kind == token.STRING {
					fieldName := strings.Trim(key.Value, `"`)
					fieldType := p.inferTypeFromValue(kv.Value)

					// Use the proper type mapping that handles arrays, pointers etc.
					// Count array depth for nested arrays like [][]string -> string[][]
					originalType := fieldType
					arrayDepth := 0
					for strings.HasPrefix(fieldType, "[]") {
						fieldType = strings.TrimPrefix(fieldType, "[]")
						arrayDepth++
					}

					// Map the base element type
					baseType := p.mapGoTypeToTypeScript(fieldType)

					// Build TypeScript type with correct array notation
					tsType := baseType + strings.Repeat("[]", arrayDepth)

					fields = append(fields, FieldInfo{
						Name:           strings.Title(fieldName),
						Type:           originalType,
						TypescriptType: tsType,
						JsonName:       fieldName,
						Required:       true, // gin.H fields are always present
					})
				}
			}
		}
	}

	return fields
}

// inferTypeFromValue infers Go type from AST value expression
func (p *Parser) inferTypeFromValue(value ast.Expr) string {
	switch v := value.(type) {
	case *ast.BasicLit:
		switch v.Kind {
		case token.STRING:
			return "string"
		case token.INT:
			return "int"
		case token.FLOAT:
			return "float64"
		}
	case *ast.Ident:
		if v.Name == "true" || v.Name == "false" {
			return "bool"
		}
	case *ast.CompositeLit:
		if arrayType, ok := v.Type.(*ast.ArrayType); ok {
			if ident, ok := arrayType.Elt.(*ast.Ident); ok {
				return "[]" + ident.Name
			}
		}
		return "[]interface{}"
	}
	return "interface{}"
}

// extractBindingType extracts a ResponseType from a binding variable
func (p *Parser) extractBindingType(varName string, inlineStructs map[string]*ast.StructType) *ResponseType {
	return p.extractBindingTypeWithContext(varName, inlineStructs, "")
}

// extractBindingTypeWithContext extracts a ResponseType from a binding variable with handler context
func (p *Parser) extractBindingTypeWithContext(varName string, inlineStructs map[string]*ast.StructType, handlerName string) *ResponseType {
	// Check inline structs first
	if structType, exists := inlineStructs[varName]; exists {
		// Generate a name for the anonymous struct based on context
		name := strings.Title(varName)
		if handlerName != "" {
			// Use handler name for unique naming: HandlerRequestBody, PostHandlerRequestBody, etc.
			name = handlerName + "RequestBody"
		} else if !strings.HasSuffix(name, "Params") && !strings.HasSuffix(name, "Request") {
			name += "QueryParams" // Default for query binding
		}

		return &ResponseType{
			Name:       name,
			Anonymous:  true,
			Package:    p.packageName,
			Fields:     p.extractStructFields(structType),
			StructType: structType,
		}
	}

	// Check named structs
	return p.extractFromTypeName(varName)
}

// extractFromIdent extracts ResponseType from an identifier
func (p *Parser) extractFromIdent(name string, inlineStructs map[string]*ast.StructType) *ResponseType {
	// Check inline structs first
	if structType, exists := inlineStructs[name]; exists {
		return &ResponseType{
			Name:       name,
			Anonymous:  true,
			Package:    p.packageName,
			Fields:     p.extractStructFields(structType),
			StructType: structType,
		}
	}

	// Check named structs
	return p.extractFromTypeName(name)
}

// extractFromTypeName extracts ResponseType from a type name
func (p *Parser) extractFromTypeName(typeName string) *ResponseType {
	// Check if it's a regular struct
	if structType, exists := p.structs[typeName]; exists {
		return &ResponseType{
			Name:       typeName,
			Anonymous:  false,
			Package:    p.packageName,
			Fields:     p.extractStructFields(structType),
			StructType: structType,
		}
	}

	// Check if it's an enum
	if enumValues, exists := p.enums[typeName]; exists {
		return &ResponseType{
			Name:       typeName,
			Anonymous:  false,
			Package:    p.packageName,
			IsEnum:     true,
			EnumValues: enumValues,
		}
	}

	return nil
}

// extractStructFields extracts field information from a struct type
func (p *Parser) extractStructFields(structType *ast.StructType) []FieldInfo {
	var fields []FieldInfo

	for _, field := range structType.Fields.List {
		for _, name := range field.Names {
			goType := p.getTypeString(field.Type)
			tsType := p.mapToTypeScript(field.Type)
			fieldInfo := FieldInfo{
				Name:           name.Name,
				Type:           goType,
				TypescriptType: tsType,
				JsonName:       name.Name, // Default to field name
				Required:       true,      // Default to required unless omitempty is found
			}


			// Parse struct tags
			if field.Tag != nil {
				tag := strings.Trim(field.Tag.Value, "`")
				fieldInfo.Tag = tag
				fieldInfo.parseStructTag(tag)
			}

			// Check for pointer types
			if _, ok := field.Type.(*ast.StarExpr); ok {
				fieldInfo.IsPointer = true
			}

			// Check for array types
			if _, ok := field.Type.(*ast.ArrayType); ok {
				fieldInfo.IsArray = true
			}

			// Check if field type is an enum
			typeName := p.getBaseTypeName(field.Type)
			if _, exists := p.enums[typeName]; exists {
				fieldInfo.IsEnum = true
			}

			fields = append(fields, fieldInfo)
		}
	}

	return fields
}

// collectNestedAnonymousStructs recursively collects all anonymous structs within a struct type
func (p *Parser) collectNestedAnonymousStructs(structType *ast.StructType, result *ParseResult, parentName string, fieldIndex int) {
	for i, field := range structType.Fields.List {
		fieldName := ""
		if len(field.Names) > 0 {
			fieldName = field.Names[0].Name
		} else {
			// Embedded struct
			fieldName = p.getBaseTypeName(field.Type)
		}
		
		// Generate a unique name for this nested struct
		nestedStructName := parentName
		if fieldName != "" {
			nestedStructName += strings.Title(fieldName)
		} else {
			nestedStructName += fmt.Sprintf("Item%d", i)
		}

		// Check if this field is an array/slice of anonymous struct
		if arrayType, ok := field.Type.(*ast.ArrayType); ok {
			if structType, ok := arrayType.Elt.(*ast.StructType); ok {
				// Create a response type for this anonymous struct
				respType := &ResponseType{
					Name:       nestedStructName,
					Anonymous:  true,
					Package:    p.packageName,
					Fields:     p.extractStructFields(structType),
					StructType: structType,
				}
				result.ResponseTypes = append(result.ResponseTypes, *respType)
				
				// Recursively collect nested structs within this anonymous struct
				p.collectNestedAnonymousStructs(structType, result, nestedStructName, i)
			}
		}
		
		// Check if this field is a pointer to an anonymous struct
		if starExpr, ok := field.Type.(*ast.StarExpr); ok {
			if structType, ok := starExpr.X.(*ast.StructType); ok {
				// Create a response type for this anonymous struct
				respType := &ResponseType{
					Name:       nestedStructName,
					Anonymous:  true,
					Package:    p.packageName,
					Fields:     p.extractStructFields(structType),
					StructType: structType,
				}
				result.ResponseTypes = append(result.ResponseTypes, *respType)
				
				// Recursively collect nested structs within this anonymous struct
				p.collectNestedAnonymousStructs(structType, result, nestedStructName, i)
			}
		}
		
		// Check if this field is a direct anonymous struct
		if structType, ok := field.Type.(*ast.StructType); ok {
			// Create a response type for this anonymous struct
			respType := &ResponseType{
				Name:       nestedStructName,
				Anonymous:  true,
				Package:    p.packageName,
				Fields:     p.extractStructFields(structType),
				StructType: structType,
			}
			result.ResponseTypes = append(result.ResponseTypes, *respType)
			
			// Recursively collect nested structs within this anonymous struct
			p.collectNestedAnonymousStructs(structType, result, nestedStructName, i)
		}
	}
}

// parseStructTag parses struct tags to extract json, form names and required status
func (f *FieldInfo) parseStructTag(tag string) {
	// Simple tag parsing - extract json and form tags
	parts := strings.Split(tag, " ")
	for _, part := range parts {
		if strings.HasPrefix(part, "json:") {
			jsonTag := strings.Trim(strings.TrimPrefix(part, "json:"), "\"")
			if jsonTag != "-" {
				tagParts := strings.Split(jsonTag, ",")
				if len(tagParts) > 0 && tagParts[0] != "" {
					f.JsonName = tagParts[0]
				}
				f.Required = !strings.Contains(jsonTag, "omitempty")
			}
		} else if strings.HasPrefix(part, "form:") {
			formTag := strings.Trim(strings.TrimPrefix(part, "form:"), "\"")
			if formTag != "-" {
				tagParts := strings.Split(formTag, ",")
				if len(tagParts) > 0 && tagParts[0] != "" {
					f.FormName = tagParts[0]
				}
				if !f.Required { // Only set from form if not already set by json
					f.Required = !strings.Contains(formTag, "omitempty")
				}
			}
		}
	}
}

// getTypeString converts an AST type expression to a string
func (p *Parser) getTypeString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + p.getTypeString(t.X)
	case *ast.ArrayType:
		return "[]" + p.getTypeString(t.Elt)
	case *ast.SelectorExpr:
		return p.getTypeString(t.X) + "." + t.Sel.Name
	case *ast.MapType:
		return "map[" + p.getTypeString(t.Key) + "]" + p.getTypeString(t.Value)
	default:
		return "interface{}"
	}
}

// getBaseTypeName extracts the base type name from a type expression
func (p *Parser) getBaseTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return p.getBaseTypeName(t.X)
	case *ast.ArrayType:
		return p.getBaseTypeName(t.Elt)
	case *ast.SelectorExpr:
		return t.Sel.Name
	default:
		return ""
	}
}

// mapToTypeScript maps Go types to TypeScript types
func (p *Parser) mapToTypeScript(expr ast.Expr) string {
	goType := p.getTypeString(expr)

	// Handle pointers
	if strings.HasPrefix(goType, "*") {
		baseType := p.mapGoTypeToTypeScript(strings.TrimPrefix(goType, "*"))
		return baseType + " | null"
	}

	// Handle arrays (including nested arrays like [][]string)
	if strings.HasPrefix(goType, "[]") {
		// Count array depth for nested arrays
		arrayDepth := 0
		for strings.HasPrefix(goType, "[]") {
			goType = strings.TrimPrefix(goType, "[]")
			arrayDepth++
		}

		// Map the base element type
		baseType := p.mapGoTypeToTypeScript(goType)

		// Build TypeScript type with correct array notation
		result := baseType + strings.Repeat("[]", arrayDepth)
		return result
	}

	return p.mapGoTypeToTypeScript(goType)
}

// mapGoTypeToTypeScript maps basic Go types to TypeScript
func (p *Parser) mapGoTypeToTypeScript(goType string) string {
	switch goType {
	case "string":
		return "string"
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
		return "number"
	case "bool":
		return "boolean"
	case "interface{}":
		return "any"
	case "gin.H":
		return "Record<string, any>"
	// Handle common third-party types
	case "time.Time":
		return "string" // ISO date string
	case "decimal.Decimal":
		return "number"
	case "uuid.UUID":
		return "string"
	case "json.RawMessage":
		return "any"
	case "decimal.NullDecimal":
		return "number"
	default:
		// Check if it's an enum
		if _, exists := p.enums[goType]; exists {
			return goType // Keep enum name as is
		}
		// For custom types, keep the name
		return goType
	}
}