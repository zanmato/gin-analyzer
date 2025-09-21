package parser

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

var ErrHandlerNotFound = errors.New("handler not found")

// ProjectParser handles parsing entire projects with routes and handlers
type ProjectParser struct {
	fileSet *token.FileSet

	// Configuration
	routerFilePath string
	projectRoot    string

	// Project-wide data
	handlerFunctions map[string]*HandlerFunction
	structs          map[string]*ast.StructType
	enums            map[string][]EnumValue
	routeGroups      map[string]*RouteGroup
	
	// Track which types are actually referenced in handlers
	referencedTypes map[string]bool
}

// NewProjectParser creates a new project parser
func NewProjectParser(routerFilePath, projectRoot string) *ProjectParser {
	return &ProjectParser{
		fileSet:          token.NewFileSet(),
		routerFilePath:   routerFilePath,
		projectRoot:      projectRoot,
		handlerFunctions: make(map[string]*HandlerFunction),
		structs:          make(map[string]*ast.StructType),
		enums:            make(map[string][]EnumValue),
		routeGroups:      make(map[string]*RouteGroup),
		referencedTypes:  make(map[string]bool),
	}
}

// Parse parses the entire project and returns all routes with their handlers
func (pp *ProjectParser) Parse() (*ProjectParseResult, error) {
	// Step 1: Parse the project root to find all handler functions and types
	if err := pp.parseProjectRoot(); err != nil {
		return nil, fmt.Errorf("failed to parse project root: %w", err)
	}

	// Step 2: Parse the router file to extract routes
	routes, err := pp.parseRouterFile()
	if err != nil {
		return nil, fmt.Errorf("failed to parse router file: %w", err)
	}

	// Step 3: Analyze each route's handler
	for i := range routes {
		if err := pp.analyzeRouteHandler(&routes[i]); err != nil {
			if errors.Is(err, ErrHandlerNotFound) {
				// TODO: log error
				continue
			}

			return nil, fmt.Errorf("failed to analyze handler for route %s %s: %w", routes[i].Method, routes[i].Path, err)
		}
	}

	// Collect all response types from routes
	// Note: Query params are excluded as they are handled inline in composables
	var allResponseTypes []ResponseType
	for _, route := range routes {
		// Query params are handled inline in composables, so don't include them in interfaces
		// if route.QueryParams != nil {
		//     allResponseTypes = append(allResponseTypes, *route.QueryParams)
		// }
		if route.RequestBody != nil {
			allResponseTypes = append(allResponseTypes, *route.RequestBody)
		}
		if route.Response != nil {
			allResponseTypes = append(allResponseTypes, *route.Response)
		}
	}

	// Add all types found in the project (structs and enums)
	allResponseTypes = append(allResponseTypes, pp.getAllProjectTypes()...)

	// After routes have been analyzed and types marked as referenced,
	// recursively mark nested types within referenced types as referenced
	pp.markNestedReferencedTypes()

	return &ProjectParseResult{
		Routes:           routes,
		ResponseTypes:    allResponseTypes,
		RouteGroups:      pp.routeGroups,
		HandlerFunctions: pp.handlerFunctions,
		ReferencedTypes:  pp.referencedTypes,
	}, nil
}

// getAllProjectTypes converts collected structs and enums to ResponseType objects
func (pp *ProjectParser) getAllProjectTypes() []ResponseType {
	var types []ResponseType

	// Convert structs to ResponseType
	for fullName, structType := range pp.structs {
		// Extract package and type name
		parts := strings.Split(fullName, ".")
		if len(parts) != 2 {
			continue
		}
		packageName, typeName := parts[0], parts[1]

		// Create a single-file parser to extract field information
		singleParser := NewParser()
		singleParser.packageName = packageName

		responseType := &ResponseType{
			Name:       typeName,
			Package:    packageName,
			Anonymous:  false,
			Fields:     singleParser.extractStructFields(structType),
			StructType: structType,
		}
		types = append(types, *responseType)
	}

	// Convert enums to ResponseType
	for fullName, enumValues := range pp.enums {
		// Extract package and type name
		parts := strings.Split(fullName, ".")
		if len(parts) != 2 {
			continue
		}
		packageName, typeName := parts[0], parts[1]

		responseType := &ResponseType{
			Name:       typeName,
			Package:    packageName,
			IsEnum:     true,
			EnumValues: enumValues,
		}
		types = append(types, *responseType)
	}

	return types
}

// parseProjectRoot walks the project root and collects all handler functions and types
func (pp *ProjectParser) parseProjectRoot() error {
	return filepath.Walk(pp.projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip non-Go files and test files
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".go") && !strings.HasSuffix(info.Name(), "_test.go") {
			if err := pp.parseGoFile(path); err != nil {
				// Log warning but continue parsing other files
				fmt.Printf("Warning: failed to parse file %s: %v\n", path, err)
			}
		}
		return nil
	})
}

// parseGoFile parses a single Go file and extracts handler functions and types
func (pp *ProjectParser) parseGoFile(filePath string) error {
	node, err := parser.ParseFile(pp.fileSet, filePath, nil, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("failed to parse %s: %w", filePath, err)
	}

	packageName := node.Name.Name

	// Create a single-file parser to extract types and enums
	singleParser := NewParser()
	singleParser.file = node
	singleParser.packageName = packageName

	// Collect types from this file
	if err := singleParser.collectTypes(); err != nil {
		return fmt.Errorf("failed to collect types from %s: %w", filePath, err)
	}

	// Merge types into project-wide collections
	for name, structType := range singleParser.structs {
		key := packageName + "." + name
		pp.structs[key] = structType
	}

	for name, enumValues := range singleParser.enums {
		key := packageName + "." + name
		pp.enums[key] = enumValues
	}

	// Collect handler functions
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			if pp.isGinHandler(fn) {
				key := packageName + "." + fn.Name.Name
				pp.handlerFunctions[key] = &HandlerFunction{
					Package:   packageName,
					Name:      fn.Name.Name,
					Func:      fn,
					File:      filePath,
					Anonymous: false,
				}
			} else if pp.isHandlerFactory(fn) {
				key := packageName + "." + fn.Name.Name
				pp.handlerFunctions[key] = &HandlerFunction{
					Package:   packageName,
					Name:      fn.Name.Name,
					Func:      fn,
					File:      filePath,
					Anonymous: false,
				}
			}
		}
		return true
	})

	return nil
}

// parseRouterFile parses the router file and extracts route definitions
func (pp *ProjectParser) parseRouterFile() ([]Route, error) {
	node, err := parser.ParseFile(pp.fileSet, pp.routerFilePath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse router file: %w", err)
	}

	var routes []Route

	// Find router functions (functions that return *gin.Engine)
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && pp.isRouterFunction(fn) {
			routerRoutes := pp.parseRouterFunction(fn, node.Name.Name)
			routes = append(routes, routerRoutes...)
		}
		return true
	})

	return routes, nil
}

// isRouterFunction checks if a function returns *gin.Engine
func (pp *ProjectParser) isRouterFunction(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		return false
	}

	result := fn.Type.Results.List[0]
	if starExpr, ok := result.Type.(*ast.StarExpr); ok {
		if selExpr, ok := starExpr.X.(*ast.SelectorExpr); ok {
			if x, ok := selExpr.X.(*ast.Ident); ok {
				return x.Name == "gin" && selExpr.Sel.Name == "Engine"
			}
		}
	}
	return false
}

// parseRouterFunction parses a router function and extracts all routes
func (pp *ProjectParser) parseRouterFunction(fn *ast.FuncDecl, packageName string) []Route {
	var routes []Route

	// Find the main router variable (usually r := gin.Default())
	var routerVar *ast.Ident
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if routerVar != nil {
			return false
		}
		if assignStmt, ok := n.(*ast.AssignStmt); ok {
			if len(assignStmt.Lhs) == 1 && len(assignStmt.Rhs) == 1 {
				if call, ok := assignStmt.Rhs[0].(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "gin" {
							if sel.Sel.Name == "Default" || sel.Sel.Name == "New" {
								if ident, ok := assignStmt.Lhs[0].(*ast.Ident); ok {
									routerVar = ident
									return false
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	if routerVar == nil {
		return routes
	}

	// Initialize route groups with the main router
	pp.routeGroups = make(map[string]*RouteGroup)
	pp.routeGroups[routerVar.Name] = &RouteGroup{
		Variable:   routerVar.Name,
		Prefix:     "",
		Parent:     nil,
		FullPrefix: "",
	}

	// Parse route groups and individual routes
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			// Handle route group assignments: api := r.Group("/api")
			pp.parseRouteGroupAssignment(node)
		case *ast.CallExpr:
			// Handle HTTP method calls: r.GET("/path", handler)
			if route := pp.parseRouteCall(node, packageName); route != nil {
				routes = append(routes, *route)
			}
		}
		return true
	})

	return routes
}

// parseRouteGroupAssignment parses route group assignments
func (pp *ProjectParser) parseRouteGroupAssignment(node *ast.AssignStmt) {
	if len(node.Lhs) != 1 || len(node.Rhs) != 1 {
		return
	}

	ident, ok := node.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}

	call, ok := node.Rhs[0].(*ast.CallExpr)
	if !ok {
		return
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Group" || len(call.Args) == 0 {
		return
	}

	parentIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}

	parent, exists := pp.routeGroups[parentIdent.Name]
	if !exists {
		return
	}

	pathLit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return
	}

	groupPrefix := strings.Trim(pathLit.Value, `"`)
	fullPrefix := parent.FullPrefix + groupPrefix

	pp.routeGroups[ident.Name] = &RouteGroup{
		Variable:   ident.Name,
		Prefix:     groupPrefix,
		Parent:     parent,
		FullPrefix: fullPrefix,
	}
}

// parseRouteCall parses HTTP method calls and creates Route objects
func (pp *ProjectParser) parseRouteCall(node *ast.CallExpr, packageName string) *Route {
	sel, ok := node.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}

	// Check if it's an HTTP method
	httpMethods := map[string]bool{
		"GET": true, "POST": true, "PUT": true, "DELETE": true,
		"PATCH": true, "HEAD": true, "OPTIONS": true,
	}

	if !httpMethods[sel.Sel.Name] || len(node.Args) < 2 {
		return nil
	}

	// Get the router/group variable
	groupIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}

	group, exists := pp.routeGroups[groupIdent.Name]
	if !exists {
		return nil
	}

	// Get the path
	pathLit, ok := node.Args[0].(*ast.BasicLit)
	if !ok {
		return nil
	}

	relativePath := strings.Trim(pathLit.Value, `"`)
	fullPath := group.FullPrefix + relativePath

	// Get the handler
	handlerArg := node.Args[len(node.Args)-1]
	handler, handlerPackage := pp.extractHandler(handlerArg, packageName)

	// Build route groups hierarchy
	var routeGroupsHierarchy []string
	current := group
	for current != nil && current.Prefix != "" {
		routeGroupsHierarchy = append([]string{strings.Trim(current.Prefix, "/")}, routeGroupsHierarchy...)
		current = current.Parent
	}

	return &Route{
		Method:         sel.Sel.Name,
		Path:           fullPath,
		RouteGroups:    routeGroupsHierarchy,
		Handler:        handler,
		HandlerPackage: handlerPackage,
	}
}

// extractHandler extracts handler information from a handler argument
func (pp *ProjectParser) extractHandler(handlerArg ast.Expr, packageName string) (string, string) {
	switch h := handlerArg.(type) {
	case *ast.Ident:
		// Named function: Handler
		return h.Name, packageName
	case *ast.SelectorExpr:
		// External handler: package.Handler
		if x, ok := h.X.(*ast.Ident); ok {
			return x.Name + "." + h.Sel.Name, x.Name
		}
	case *ast.FuncLit:
		// Anonymous function
		return "anonymous", packageName
	case *ast.CallExpr:
		// Function call (handler factory): HandlerFactory()
		if fun, ok := h.Fun.(*ast.Ident); ok {
			// Return the function name being called
			return fun.Name, packageName
		}
		// Handle selector expressions in function calls (e.g., pkg.HandlerFactory())
		if sel, ok := h.Fun.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok {
				return x.Name + "." + sel.Sel.Name, x.Name
			}
		}
	}
	return "unknown", packageName
}

// isHandlerFactory checks if a function returns gin.HandlerFunc
func (pp *ProjectParser) isHandlerFactory(fn *ast.FuncDecl) bool {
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

// isGinHandler checks if a function is a gin handler (takes *gin.Context)
func (pp *ProjectParser) isGinHandler(fn *ast.FuncDecl) bool {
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

// analyzeRouteHandler analyzes a route's handler and extracts request/response types
func (pp *ProjectParser) analyzeRouteHandler(route *Route) error {
	// Find the handler function
	var handlerFunc *ast.FuncDecl
	var handlerPackage string

	if route.Handler == "anonymous" {
		// For anonymous handlers, we'll parse them inline (handled in parseRouteCall)
		return pp.analyzeInlineHandler(route)
	}

	// Look for named handler function
	handlerKey := route.HandlerPackage + "." + route.Handler
	if handlerFn, exists := pp.handlerFunctions[handlerKey]; exists {
		handlerFunc = handlerFn.Func
		handlerPackage = handlerFn.Package
		route.HandlerFunc = handlerFn
	} else {
		// Try without package prefix (same package)
		if handlerFn, exists := pp.handlerFunctions[route.Handler]; exists {
			handlerFunc = handlerFn.Func
			handlerPackage = handlerFn.Package
			route.HandlerFunc = handlerFn
		} else {
			return fmt.Errorf("%w (%s)", ErrHandlerNotFound, route.Handler)
		}
	}

	// Create a parser for this specific handler
	handlerParser := NewParser()
	handlerParser.packageName = handlerPackage
	handlerParser.structs = pp.structs
	handlerParser.enums = pp.enums

	// Parse the handler function
	if handlerFunc.Body != nil {
		inlineStructs := handlerParser.collectInlineStructs(handlerFunc.Body)

		// Create a temporary result to hold the parsed data
		result := &ParseResult{
			ResponseTypes:    []ResponseType{},
			QueryParamTypes:  []ResponseType{},
			RequestBodyTypes: []ResponseType{},
		}

		// Analyze the handler with handler name context
		handlerParser.analyzeResponseCallsWithHandler(handlerFunc.Body, inlineStructs, result, route.Handler)
		handlerParser.analyzeBindingCallsWithHandler(handlerFunc.Body, inlineStructs, result, route.Handler)

		// Collect nested anonymous structs from inline structs
		for name, structType := range inlineStructs {
			handlerParser.collectNestedAnonymousStructs(structType, result, strings.Title(name), 0)
		}

		// Track referenced types directly from the AST
		pp.trackReferencedTypesFromHandler(handlerFunc.Body, handlerPackage)

		// Recursively collect referenced struct types
		pp.collectReferencedStructTypes(result, handlerPackage)

		// Assign the results to the route
		if len(result.QueryParamTypes) > 0 {
			route.QueryParams = &result.QueryParamTypes[0]
		}
		if len(result.RequestBodyTypes) > 0 {
			route.RequestBody = &result.RequestBodyTypes[0]
		}
		if len(result.ResponseTypes) > 0 {
			route.Response = &result.ResponseTypes[0]
		}
	}

	return nil
}

// collectReferencedStructTypes recursively collects all referenced struct types
func (pp *ProjectParser) collectReferencedStructTypes(result *ParseResult, packageName string) {
	// Create a parser to extract field information
	singleParser := NewParser()
	singleParser.packageName = packageName
	singleParser.structs = pp.structs
	singleParser.enums = pp.enums

	// Keep track of which types we've already processed to avoid infinite loops
	processedTypes := make(map[string]bool)

	// Keep processing until no new types are added
	for {
		initialCount := len(result.ResponseTypes)

		// Create a copy of the current response types to process
		currentTypes := make([]ResponseType, len(result.ResponseTypes))
		copy(currentTypes, result.ResponseTypes)

		// Process all current response types
		for _, respType := range currentTypes {
			// Create a unique key for this type
			typeKey := respType.Package + "." + respType.Name

			// Skip if we've already processed this type
			if processedTypes[typeKey] {
				continue
			}

			// Mark this type as processed
			processedTypes[typeKey] = true

			// For each field in the response type, check if it references a struct
			for _, field := range respType.Fields {
				// Extract the base type name
				typeName := field.Type

				// Remove pointer prefix if present
				if strings.HasPrefix(typeName, "*") {
					typeName = strings.TrimPrefix(typeName, "*")
				}

				// Remove array prefix if present
				if strings.HasPrefix(typeName, "[]") {
					typeName = strings.TrimPrefix(typeName, "[]")
				}

				// Skip primitive types
				if typeName == "string" || typeName == "int" || typeName == "bool" || typeName == "float64" || typeName == "interface{}" {
					continue
				}

				// Check if this is a selector expression (e.g., common.Metadata)
				var fullTypeName string
				var targetPackage string
				if strings.Contains(typeName, ".") {
					fullTypeName = typeName
					parts := strings.Split(typeName, ".")
					if len(parts) == 2 {
						targetPackage = parts[0]
						typeName = parts[1]
					}
				} else {
					// First try the current package
					fullTypeName = packageName + "." + typeName
					targetPackage = packageName

					// If not found in current package, search all packages
					if _, exists := pp.structs[fullTypeName]; !exists {
						for structKey := range pp.structs {
							parts := strings.Split(structKey, ".")
							if len(parts) == 2 && parts[1] == typeName {
								fullTypeName = structKey
								targetPackage = parts[0]
								break
							}
						}
					}
				}

				// Check if we have this struct definition
				if structType, exists := pp.structs[fullTypeName]; exists {
					// Check if we've already added this type to avoid duplicates
					alreadyAdded := false
					for _, existingType := range result.ResponseTypes {
						if existingType.Name == typeName && existingType.Package == targetPackage {
							alreadyAdded = true
							break
						}
					}

					if !alreadyAdded {
						// Create a response type for this struct
						newRespType := &ResponseType{
							Name:       typeName,
							Package:    targetPackage,
							Anonymous:  false,
							Fields:     singleParser.extractStructFields(structType),
							StructType: structType,
						}
						result.ResponseTypes = append(result.ResponseTypes, *newRespType)
					}

					// Mark this type as referenced
					pp.referencedTypes[fullTypeName] = true
				}
			}
		}

		// If no new types were added, we're done
		if len(result.ResponseTypes) == initialCount {
			break
		}
	}
}

// analyzeInlineHandler analyzes inline anonymous handlers
func (pp *ProjectParser) analyzeInlineHandler(route *Route) error {
	// For inline handlers, we need to find the function literal in the route definition
	// This is more complex and would require storing the AST node reference
	// For now, we'll use a simplified approach that works for the basic case

	// Anonymous handlers currently have limited support
	// The gin.H response type naming would use "anonymous" as handler name
	// which gets converted to "AnonymousResponse" in extractResponseTypeWithHandler

	return nil
}

// }

// trackReferencedTypesFromHandler tracks all referenced types in a handler function

// trackReferencedTypesFromHandler tracks all referenced types in a handler function
func (pp *ProjectParser) trackReferencedTypesFromHandler(body *ast.BlockStmt, packageName string) {
	ast.Inspect(body, func(n ast.Node) bool {
		// Look for c.JSON() calls
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "JSON" && len(call.Args) >= 2 {
					// c.JSON(statusCode, responseData)
					responseArg := call.Args[1]
					pp.trackReferencedTypesFromExpr(responseArg, packageName)
				}
			}
		}
		
		// Look for binding calls
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				bindMethods := map[string]bool{
					"Bind": true, "BindJSON": true, "BindQuery": true,
					"ShouldBind": true, "ShouldBindJSON": true, "ShouldBindQuery": true,
				}
				
				if bindMethods[sel.Sel.Name] && len(call.Args) > 0 {
					if unary, ok := call.Args[0].(*ast.UnaryExpr); ok && unary.Op == token.AND {
						if ident, ok := unary.X.(*ast.Ident); ok {
							// Track the type of the variable being bound
							// We can't determine the exact type here, but we could parse the variable declaration
							// For now, we'll just track any struct types we find in the function body
							_ = ident // Mark as used to avoid compiler error
						}
					}
				}
			}
		}
		
		return true
	})
}

// trackReferencedTypesFromExpr tracks referenced types from an expression
func (pp *ProjectParser) trackReferencedTypesFromExpr(expr ast.Expr, packageName string) {
	switch e := expr.(type) {
	case *ast.Ident:
		// Direct variable reference: c.JSON(200, user)
		// We can't determine the type here without more context
		
	case *ast.CompositeLit:
		// Handle struct literals: c.JSON(200, Product{})
		if ident, ok := e.Type.(*ast.Ident); ok {
			pp.referencedTypes[packageName+"."+ident.Name] = true
			// Also track nested field types
			if structType, exists := pp.structs[packageName+"."+ident.Name]; exists {
				pp.trackReferencedTypesFromStruct(structType, packageName)
			}
		}
		
		// Handle array/slice literals: c.JSON(200, []Product{})
		if arrayType, ok := e.Type.(*ast.ArrayType); ok {
			if ident, ok := arrayType.Elt.(*ast.Ident); ok {
				pp.referencedTypes[packageName+"."+ident.Name] = true
				// Also track nested field types
				if structType, exists := pp.structs[packageName+"."+ident.Name]; exists {
					pp.trackReferencedTypesFromStruct(structType, packageName)
				}
			}
		}
		
	case *ast.IndexExpr:
		// Handle gin.H: c.JSON(200, gin.H{"key": "value"})
		// No specific type to track here
		
	}
}

// trackReferencedTypesFromStruct recursively tracks all referenced types from a struct
func (pp *ProjectParser) trackReferencedTypesFromStruct(structType *ast.StructType, packageName string) {
	for _, field := range structType.Fields.List {
		// Track the base type name
		typeName := pp.getBaseTypeName(field.Type)
		if typeName != "" && typeName != "string" && typeName != "int" && typeName != "bool" && typeName != "float64" && typeName != "interface{}" {
			// Check if this is a selector expression (e.g., common.Metadata)
			if selExpr, ok := field.Type.(*ast.SelectorExpr); ok {
				if x, ok := selExpr.X.(*ast.Ident); ok {
					fullName := x.Name + "." + selExpr.Sel.Name
					pp.referencedTypes[fullName] = true
				}
			} else {
				// Regular type reference
				fullName := packageName + "." + typeName
				pp.referencedTypes[fullName] = true
			}
		}
		
		// Handle array types
		if arrayType, ok := field.Type.(*ast.ArrayType); ok {
			elementTypeName := pp.getBaseTypeName(arrayType.Elt)
			if elementTypeName != "" && elementTypeName != "string" && elementTypeName != "int" && elementTypeName != "bool" && elementTypeName != "float64" && elementTypeName != "interface{}" {
				// Check if this is a selector expression (e.g., common.Metadata)
				if selExpr, ok := arrayType.Elt.(*ast.SelectorExpr); ok {
					if x, ok := selExpr.X.(*ast.Ident); ok {
						fullName := x.Name + "." + selExpr.Sel.Name
						pp.referencedTypes[fullName] = true
					}
				} else {
					// Regular type reference
					fullName := packageName + "." + elementTypeName
					pp.referencedTypes[fullName] = true
				}
			}
		}
		
		// Handle pointer types
		if starExpr, ok := field.Type.(*ast.StarExpr); ok {
			pointerTypeName := pp.getBaseTypeName(starExpr.X)
			if pointerTypeName != "" && pointerTypeName != "string" && pointerTypeName != "int" && pointerTypeName != "bool" && pointerTypeName != "float64" && pointerTypeName != "interface{}" {
				// Check if this is a selector expression (e.g., common.Metadata)
				if selExpr, ok := starExpr.X.(*ast.SelectorExpr); ok {
					if x, ok := selExpr.X.(*ast.Ident); ok {
						fullName := x.Name + "." + selExpr.Sel.Name
						pp.referencedTypes[fullName] = true
					}
				} else {
					// Regular type reference
					fullName := packageName + "." + pointerTypeName
					pp.referencedTypes[fullName] = true
				}
			}
		}
	}
}

// getBaseTypeName extracts the base type name from a type expression
func (pp *ProjectParser) getBaseTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return pp.getBaseTypeName(t.X)
	case *ast.ArrayType:
		return pp.getBaseTypeName(t.Elt)
	case *ast.SelectorExpr:
		return t.Sel.Name
	default:
		return ""
	}
}

// markNestedReferencedTypes recursively marks nested types within already referenced types
func (pp *ProjectParser) markNestedReferencedTypes() {
	processed := make(map[string]bool)

	// Keep processing until no new types are marked as referenced
	for {
		initialCount := len(pp.referencedTypes)

		// Process all currently referenced types
		for fullTypeName := range pp.referencedTypes {
			if processed[fullTypeName] {
				continue
			}
			processed[fullTypeName] = true

			// Find the struct definition for this type
			if structType, exists := pp.structs[fullTypeName]; exists {
				// Extract package name from full type name
				parts := strings.Split(fullTypeName, ".")
				if len(parts) == 2 {
					packageName := parts[0]
					pp.trackReferencedTypesFromStruct(structType, packageName)
				}
			}
			// Note: Enums don't contain nested types, so we don't need to recurse into them
			// They get marked as referenced by trackReferencedTypesFromStruct when processing structs that use them
		}

		// If no new types were marked as referenced, we're done
		if len(pp.referencedTypes) == initialCount {
			break
		}
	}
}

// trackReferencedType tracks a referenced type
func (pp *ProjectParser) trackReferencedType(fullName string) {
	pp.referencedTypes[fullName] = true
}
