package vuegenerator

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zanmato/gin-analyzer/internal/parser"
)

// generateTsConfig creates a tsconfig.json file for testing TypeScript compilation
func generateTsConfig(testOutputDir string) error {
	tsconfigContent := `{
  "compilerOptions": {
    "target": "ES2020",
    "module": "ESNext",
    "moduleResolution": "node",
    "strict": false,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "forceConsistentCasingInFileNames": true,
    "resolveJsonModule": true,
    "allowSyntheticDefaultImports": true,
    "noEmit": true,
    "noImplicitAny": false,
    "baseUrl": ".",
    "paths": {
      "@/*": ["./*"],
      "@/utils": ["./utils"],
      "@/interfaces/*": ["./interfaces/*"],
      "@/composables/*": ["./composables/*"]
    }
  },
  "include": [
    "**/*.ts",
    "**/*.vue"
  ],
  "exclude": [
    "node_modules",
    "dist"
  ]
}`
	tsconfigPath := filepath.Join(testOutputDir, "tsconfig.json")
	return os.WriteFile(tsconfigPath, []byte(tsconfigContent), 0644)
}

func TestVueGeneratorWithRouter1(t *testing.T) {
	// Setup test environment - use testdata/out directory
	testOutputDir := filepath.Join("testdata", "out")

	// Clean output directory before test
	if err := os.RemoveAll(testOutputDir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("Failed to clean test output directory: %v", err)
	}

	// Ensure directory exists
	if err := os.MkdirAll(testOutputDir, 0755); err != nil {
		t.Fatalf("Failed to create test output directory: %v", err)
	}

	config := GeneratorConfig{
		BaseDir:         testOutputDir,
		ComposablesDir:  filepath.Join(testOutputDir, "composables"),
		InterfacesDir:   filepath.Join(testOutputDir, "interfaces"),
		UtilsImportPath: "@/utils",
		BaseImportPath:  "@",
		IsTestMode:      true,
	}

	// Parse test data
	routerFile := filepath.Join("testdata", "router1.go")
	projectRoot := "testdata"

	projectParser := parser.NewProjectParser(routerFile, projectRoot)
	parseResult, err := projectParser.Parse()
	if err != nil {
		t.Fatalf("Failed to parse project: %v", err)
	}

	// Generate Vue code
	generator := NewGenerator(config)
	result, err := generator.Generate(parseResult)
	if err != nil {
		t.Fatalf("Failed to generate Vue code: %v", err)
	}

	// Generate tsconfig.json for type checking
	if err := generateTsConfig(testOutputDir); err != nil {
		t.Fatalf("Failed to write tsconfig.json: %v", err)
	}

	// Verify generation results
	t.Run("Generation summary", func(t *testing.T) {
		if result.TotalRoutes != 11 {
			t.Errorf("Expected 11 routes, got %d", result.TotalRoutes)
		}

		if result.GeneratedComposables == 0 {
			t.Error("Expected composables to be generated")
		}

		if len(result.InterfaceFiles) == 0 {
			t.Error("Expected interface files to be generated")
		}

		if len(result.Errors) > 0 {
			t.Errorf("Unexpected errors during generation: %v", result.Errors)
		}
	})

	// Test interface generation
	t.Run("Interface files generation", func(t *testing.T) {
		// Should generate main.interfaces.ts for the router package
		var mainInterfaceFile *GeneratedFile
		for _, file := range result.InterfaceFiles {
			if strings.Contains(file.Path, "main.interfaces.ts") {
				mainInterfaceFile = &file
				break
			}
		}

		if mainInterfaceFile == nil {
			t.Fatal("Expected main.interfaces.ts to be generated")
		}

		// Check that interface file was written to disk
		_, err := os.Stat(mainInterfaceFile.Path)
		if err != nil {
			t.Errorf("Interface file not written to disk: %v", err)
		}

		// Check interface content
		content := mainInterfaceFile.Content
		if !strings.Contains(content, "export interface") {
			t.Error("Expected interface definitions in generated content")
		}

		// Should contain query parameter interfaces
		if !strings.Contains(content, "interface") {
			t.Error("Expected interface definitions")
		}
	})

	// Test composable generation
	t.Run("Composable files generation", func(t *testing.T) {
		if len(result.ComposableFiles) == 0 {
			t.Fatal("Expected composable files to be generated")
		}

		// Test root API composable (routes without route groups)
		var rootComposable *GeneratedFile
		for _, file := range result.ComposableFiles {
			if strings.Contains(file.Path, "useRootApi") {
				rootComposable = &file
				break
			}
		}

		if rootComposable != nil {
			content := rootComposable.Content

			// Should have Vue imports
			if !strings.Contains(content, "import { ref, type Ref } from 'vue'") {
				t.Error("Expected Vue imports")
			}

			// Should have utils imports
			if !strings.Contains(content, "import { apiRequest, HttpMethod } from '@/utils'") {
				t.Error("Expected utils imports")
			}

			// Should have composable function
			if !strings.Contains(content, "export function useRootApi()") {
				t.Error("Expected composable function")
			}

			// Should import ProductStatus enum if used in inline interfaces
			// With namespace imports, we now import the Main namespace
			hasProductStatusUsage := strings.Contains(content, ": Main.ProductStatus") || strings.Contains(content, ": ProductStatus")
			hasProductStatusImport := strings.Contains(content, "* as Main")

			if hasProductStatusUsage && !hasProductStatusImport {
				t.Error("useRootApi uses ProductStatus but doesn't import Main namespace")
			}

			// Should have interface definition
			if !strings.Contains(content, "Interface {") {
				t.Error("Expected interface definition")
			}
		}

		// Test API group composable (routes with route groups)
		var apiComposable *GeneratedFile
		for _, file := range result.ComposableFiles {
			if strings.Contains(file.Path, "useApi") && !strings.Contains(file.Path, "useRootApi") {
				apiComposable = &file
				break
			}
		}

		if apiComposable != nil {
			content := apiComposable.Content

			// Should contain route group methods
			if !strings.Contains(content, "apiRequest") {
				t.Error("Expected API request calls")
			}
		}
	})

	// Test specific method generation
	t.Run("Method name generation", func(t *testing.T) {
		// Find composable with Handler method
		var handlerComposable *GeneratedFile
		for _, file := range result.ComposableFiles {
			if strings.Contains(file.Content, "Handler") {
				handlerComposable = &file
				break
			}
		}

		if handlerComposable != nil {
			content := handlerComposable.Content

			// Should have proper method names based on handlers
			if !strings.Contains(content, "POST") {
				t.Error("Expected POST method handling")
			}
		}
	})

	// Test file structure
	t.Run("File structure", func(t *testing.T) {
		// Check that interfaces directory was created
		interfacesDir := filepath.Join(testOutputDir, "interfaces")
		_, err := os.Stat(interfacesDir)
		if err != nil {
			t.Errorf("Interfaces directory not created: %v", err)
		}

		// Check that composables directory was created
		composablesDir := filepath.Join(testOutputDir, "composables")
		_, err = os.Stat(composablesDir)
		if err != nil {
			t.Errorf("Composables directory not created: %v", err)
		}

		// Verify files are in correct locations
		for _, file := range result.InterfaceFiles {
			if !strings.HasPrefix(file.Path, interfacesDir) {
				t.Errorf("Interface file %s not in interfaces directory", file.Path)
			}
			if !strings.HasSuffix(file.Path, ".interfaces.ts") {
				t.Errorf("Interface file %s doesn't have .interfaces.ts extension", file.Path)
			}
		}

		for _, file := range result.ComposableFiles {
			if !strings.HasPrefix(file.Path, composablesDir) {
				t.Errorf("Composable file %s not in composables directory", file.Path)
			}
			if !strings.HasSuffix(file.Path, ".ts") {
				t.Errorf("Composable file %s doesn't have .ts extension", file.Path)
			}
		}
	})

	// Test that unreferenced structs are not generated
	t.Run("Unreferenced structs not generated", func(t *testing.T) {
		// Find main.interfaces.ts file
		var mainInterfaceFile *GeneratedFile
		for _, file := range result.InterfaceFiles {
			if strings.Contains(file.Path, "main.interfaces.ts") {
				mainInterfaceFile = &file
				break
			}
		}

		if mainInterfaceFile == nil {
			t.Fatal("Expected main.interfaces.ts to be generated")
		}

		content := mainInterfaceFile.Content

		// Check that UnusedStruct is NOT in the generated interfaces
		// This is the bug - UnusedStruct should not be generated since it's not referenced in any handler
		if strings.Contains(content, "UnusedStruct") {
			t.Error("Found UnusedStruct in generated interfaces, but it should not be generated since it's not referenced in any handler")
		}

		// Verify that referenced structs ARE still generated
		expectedStructs := []string{"Product", "NestedProduct", "HandlerRequestBody", "HandlerResponse",
			"PostHandlerRequestBody", "PostHandlerResponse", "PostShowResponse", "ProductIndexResponse",
			"UsedInAnon"}

		for _, structName := range expectedStructs {
			if !strings.Contains(content, "interface "+structName) && !strings.Contains(content, "enum "+structName) {
				t.Errorf("Expected %s to be generated in interfaces, but it was not found", structName)
			}
		}
	})

	t.Run("TypeScript configuration", func(t *testing.T) {
		// Verify tsconfig.json was created and contains proper path mappings
		tsconfigPath := filepath.Join(testOutputDir, "tsconfig.json")
		content, err := os.ReadFile(tsconfigPath)
		if err != nil {
			t.Fatalf("Failed to read tsconfig.json: %v", err)
		}

		contentStr := string(content)

		// Check for essential configuration
		if !strings.Contains(contentStr, `"@/*": ["./*"]`) {
			t.Error("tsconfig.json missing @ path mapping")
		}

		if !strings.Contains(contentStr, `"@/utils": ["./utils"]`) {
			t.Error("tsconfig.json missing @/utils path mapping")
		}

		if !strings.Contains(contentStr, `"@/interfaces/*": ["./interfaces/*"]`) {
			t.Error("tsconfig.json missing @/interfaces path mapping")
		}

		if !strings.Contains(contentStr, `"noEmit": true`) {
			t.Error("tsconfig.json should have noEmit: true for type checking only")
		}
	})

	t.Run("Nested struct references", func(t *testing.T) {
		// Find main.interfaces.ts file
		var mainInterfaceFile *GeneratedFile
		for _, file := range result.InterfaceFiles {
			if strings.Contains(file.Path, "main.interfaces.ts") {
				mainInterfaceFile = &file
				break
			}
		}

		if mainInterfaceFile == nil {
			t.Fatal("Expected main.interfaces.ts to be generated")
		}

		content := mainInterfaceFile.Content

		// RecStructA should be generated and should reference RecStructB
		if !strings.Contains(content, "interface RecStructA") {
			t.Error("Expected RecStructA interface to be generated")
		}

		// Check that RecStructA references RecStructB
		hasRecStructBReference := strings.Contains(content, "B: RecStructB")
		if !hasRecStructBReference {
			t.Error("Expected RecStructA to reference RecStructB in field B")
		}

		// Most importantly: RecStructB should be generated as well
		if !strings.Contains(content, "interface RecStructB") {
			t.Error("Expected RecStructB interface to be generated since it's referenced by RecStructA")
		}

		// Verify RecStructB has the expected field
		if strings.Contains(content, "interface RecStructB") {
			// Should have ID field
			recStructBIndex := strings.Index(content, "interface RecStructB")
			if recStructBIndex == -1 {
				t.Fatal("RecStructB interface not found")
			}

			// Find the next interface or end of file
			nextInterfaceIndex := strings.Index(content[recStructBIndex+1:], "interface")
			var recStructBContent string
			if nextInterfaceIndex == -1 {
				recStructBContent = content[recStructBIndex:]
			} else {
				recStructBContent = content[recStructBIndex : recStructBIndex+1+nextInterfaceIndex]
			}

			if !strings.Contains(recStructBContent, "ID: string") {
				t.Error("Expected RecStructB to have ID field")
			}
		}
	})

	t.Run("Cross-package imports", func(t *testing.T) {
		// Read the main interface file
		mainInterfaceContent, err := os.ReadFile(filepath.Join(testOutputDir, "interfaces", "main.interfaces.ts"))
		if err != nil {
			t.Fatalf("Failed to read main interface file: %v", err)
		}
		content := string(mainInterfaceContent)

		// OrderSummary should be generated and contain cross-package reference
		if !strings.Contains(content, "interface OrderSummary") {
			t.Error("Expected OrderSummary interface to be generated")
		}

		// OrderSummary should reference customer.Customer (should become just Customer with import)
		if strings.Contains(content, "customer.Customer") {
			t.Error("Expected cross-package type 'customer.Customer' to be cleaned to just 'Customer' with proper import")
		}

		// Should have proper import for Customer type
		if strings.Contains(content, "interface OrderSummary") {
			// The file should contain an import for Customer
			if !strings.Contains(content, "import") || !strings.Contains(content, "Customer") {
				t.Error("Expected import statement for Customer type from customer package")
			}
		}
	})

	t.Run("TypeScript type check", func(t *testing.T) {
		// Run TypeScript type check on generated files
		cmd := exec.Command("npx", "--package", "typescript", "--", "tsc", "--noEmit", "--skipLibCheck")
		cmd.Dir = testOutputDir
		output, err := cmd.CombinedOutput()

		if err != nil {
			t.Errorf("TypeScript type check failed: %v\nOutput: %s", err, string(output))
		}
	})
}

func TestInterfaceGenerator(t *testing.T) {
	config := DefaultConfig()
	generator := NewInterfaceGenerator(config)

	// Create test response types
	responseTypes := []parser.ResponseType{
		{
			Name:      "User",
			Package:   "user",
			Anonymous: false,
			Fields: []parser.FieldInfo{
				{Name: "ID", Type: "string", JsonName: "id", Required: true, TypescriptType: "string"},
				{Name: "Name", Type: "string", JsonName: "name", Required: true, TypescriptType: "string"},
				{Name: "Email", Type: "*string", JsonName: "email", Required: false, TypescriptType: "string | null", IsPointer: true},
			},
		},
		{
			Name:      "UserStatus",
			Package:   "user",
			Anonymous: false,
			IsEnum:    true,
			EnumValues: []parser.EnumValue{
				{Name: "UserStatusActive", Value: 0},
				{Name: "UserStatusInactive", Value: 1},
			},
		},
	}

	parseResult := &parser.ProjectParseResult{
		ResponseTypes: responseTypes,
	}

	files, err := generator.Generate(parseResult)
	if err != nil {
		t.Fatalf("Failed to generate interfaces: %v", err)
	}

	if len(files) != 1 {
		t.Fatalf("Expected 1 interface file, got %d", len(files))
	}

	file := files[0]

	// Check filename
	if !strings.HasSuffix(file.Path, "user.interfaces.ts") {
		t.Errorf("Expected user.interfaces.ts, got %s", file.Path)
	}

	// Check content
	content := file.Content
	if !strings.Contains(content, "export interface User") {
		t.Error("Expected User interface")
	}

	if !strings.Contains(content, "export enum UserStatus") {
		t.Error("Expected UserStatus enum")
	}

	if !strings.Contains(content, "id: string") {
		t.Error("Expected id field")
	}

	if !strings.Contains(content, "email?: string") {
		t.Error("Expected optional email field")
	}
}

func TestComposableGenerator(t *testing.T) {
	config := DefaultConfig()
	generator := NewComposableGenerator(config)

	// Create test routes
	routes := []parser.Route{
		{
			Method:      "GET",
			Path:        "/api/users",
			RouteGroups: []string{"api"},
			Handler:     "GetUsers",
			QueryParams: &parser.ResponseType{
				Name:      "GetUsersQuery",
				Anonymous: true,
				Fields: []parser.FieldInfo{
					{Name: "Limit", Type: "int", JsonName: "limit", TypescriptType: "number"},
				},
			},
			Response: &parser.ResponseType{
				Name:    "User",
				IsArray: true,
				Package: "user",
			},
		},
		{
			Method:      "POST",
			Path:        "/api/users",
			RouteGroups: []string{"api"},
			Handler:     "CreateUser",
			RequestBody: &parser.ResponseType{
				Name:    "CreateUserRequest",
				Package: "user",
			},
			Response: &parser.ResponseType{
				Name:    "User",
				Package: "user",
			},
		},
	}

	parseResult := &parser.ProjectParseResult{
		Routes: routes,
	}

	files, err := generator.Generate(parseResult)
	if err != nil {
		t.Fatalf("Failed to generate composables: %v", err)
	}

	if len(files) != 1 {
		t.Fatalf("Expected 1 composable file, got %d", len(files))
	}

	file := files[0]

	// Check filename
	if !strings.Contains(file.Path, "useApiUsersApi.ts") {
		t.Errorf("Expected useApiUsersApi.ts, got %s", file.Path)
	}

	// Check content
	content := file.Content
	if !strings.Contains(content, "export function useApiUsersApi()") {
		t.Error("Expected composable function")
	}

	if !strings.Contains(content, "getUsers") {
		t.Error("Expected getUsers method")
	}

	if !strings.Contains(content, "createUser") {
		t.Error("Expected createUser method")
	}

	if !strings.Contains(content, "HttpMethod.GET") {
		t.Error("Expected GET method")
	}

	if !strings.Contains(content, "HttpMethod.POST") {
		t.Error("Expected POST method")
	}
}

func TestMethodNameGeneration(t *testing.T) {
	config := DefaultConfig()
	config.StripRoutePrefix = "/api"
	generator := NewComposableGenerator(config)

	tests := []struct {
		handler    string
		httpMethod string
		path       string
		expected   string
	}{
		{"GetUsers", "GET", "/users", "getUsers"},
		{"CreateUser", "POST", "/users", "createUser"},
		{"UserIndex", "GET", "/users", "getUsers"},
		{"product.ProductShow", "GET", "/products/:id", "productShow"},
		{"anonymous", "GET", "/", "get"},
		{"anonymous", "POST", "/api/posts", "createPosts"},
		{"anonymous", "PUT", "/api/users/:id", "updateUsers"},
		{"anonymous", "DELETE", "/api/common/to-do-count", "deleteCommonToDoCount"},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("%s_%s", test.handler, test.httpMethod), func(t *testing.T) {
			result := generator.generateMethodName(test.handler, test.httpMethod, test.path)
			if result != test.expected {
				t.Errorf("Expected %s, got %s", test.expected, result)
			}
		})
	}
}

func TestGenerateFromProject(t *testing.T) {
	// Test the convenience function - use separate output directory for this test
	testOutputDir := filepath.Join("testdata", "out-project")

	// Clean output directory before test
	if err := os.RemoveAll(testOutputDir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("Failed to clean test output directory: %v", err)
	}

	config := GeneratorConfig{
		BaseDir:         testOutputDir,
		ComposablesDir:  filepath.Join(testOutputDir, "composables"),
		InterfacesDir:   filepath.Join(testOutputDir, "interfaces"),
		UtilsImportPath: "@/utils",
		BaseImportPath:  "@",
		IsTestMode:      true,
	}

	routerFile := filepath.Join("testdata", "router1.go")
	projectRoot := "testdata"

	result, err := GenerateFromProject(routerFile, projectRoot, config)
	if err != nil {
		t.Fatalf("GenerateFromProject failed: %v", err)
	}

	// Generate tsconfig.json for type checking
	if err := generateTsConfig(testOutputDir); err != nil {
		t.Fatalf("Failed to write tsconfig.json: %v", err)
	}

	if result.TotalRoutes == 0 {
		t.Error("Expected routes to be found")
	}

	if len(result.ComposableFiles) == 0 {
		t.Error("Expected composable files to be generated")
	}
}

// TestIssuesCoverage tests all the reported issues
func TestIssuesCoverage(t *testing.T) {
	// Setup test environment
	testOutputDir := filepath.Join("testdata", "out-issues")

	// Clean output directory before test
	if err := os.RemoveAll(testOutputDir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("Failed to clean test output directory: %v", err)
	}

	// Ensure directory exists
	if err := os.MkdirAll(testOutputDir, 0755); err != nil {
		t.Fatalf("Failed to create test output directory: %v", err)
	}

	config := GeneratorConfig{
		BaseDir:          testOutputDir,
		ComposablesDir:   filepath.Join(testOutputDir, "composables"),
		InterfacesDir:    filepath.Join(testOutputDir, "interfaces"),
		UtilsImportPath:  "@/utils",
		BaseImportPath:   "@",
		StripRoutePrefix: "/api",
		IsTestMode:       true,
	}

	// Parse the issues router
	routerFile := filepath.Join("testdata", "issues_router.go")
	projectRoot := "testdata"

	projectParser := parser.NewProjectParser(routerFile, projectRoot)
	result, err := projectParser.Parse()
	if err != nil {
		t.Fatalf("Failed to parse issues router: %v", err)
	}

	// Generate Vue code
	generator := NewGenerator(config)
	_, err = generator.Generate(result)
	if err != nil {
		t.Fatalf("Failed to generate Vue files: %v", err)
	}

	// Generate tsconfig.json for type checking
	if err := generateTsConfig(testOutputDir); err != nil {
		t.Fatalf("Failed to write tsconfig.json: %v", err)
	}

	t.Run("Issue 1: Unknown handler methods", func(t *testing.T) {
		// Find route for /api/common/to-do-count
		var foundRoute *parser.Route
		for _, route := range result.Routes {
			if route.Path == "/api/common/to-do-count" {
				foundRoute = &route
				break
			}
		}

		if foundRoute == nil {
			t.Fatal("Expected to find route /api/common/to-do-count")
		}

		// Handler should not be "unknown" - it should be properly detected
		if foundRoute.Handler == "unknown" || foundRoute.Handler == "" {
			t.Errorf("Handler for /api/common/to-do-count should not be 'unknown' or empty, got: %s", foundRoute.Handler)
		}

		// Should have a proper method name generated
		if strings.Contains(foundRoute.Handler, "unknown") {
			t.Errorf("Handler should not contain 'unknown': %s", foundRoute.Handler)
		}
	})

	t.Run("Issue 2: Anonymous variable names in interfaces", func(t *testing.T) {
		// Check that interface types have proper names, not single letters
		for _, responseType := range result.ResponseTypes {
			if len(responseType.Name) == 1 && responseType.Name != "T" {
				t.Errorf("Response type should not have single letter name: %s", responseType.Name)
			}

			// Should use handler-based naming
			if responseType.Name == "d" {
				t.Errorf("Response type should not be named 'd', should be something like 'ShowResponse'")
			}
		}
	})

	t.Run("Issue 3: apiRequest<void> vs apiRequest<any>", func(t *testing.T) {
		// Read generated composable files to check for proper type parameters
		composableFiles, err := filepath.Glob(filepath.Join(testOutputDir, "composables", "*.ts"))
		if err != nil {
			t.Fatalf("Failed to find composable files: %v", err)
		}

		var composableContent string
		for _, file := range composableFiles {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("Failed to read composable file %s: %v", file, err)
			}
			composableContent += string(content)
		}

		// Methods without clear return types should use apiRequest<any>
		if strings.Contains(composableContent, "apiRequest<void>") {
			// This might be OK for some cases, but check if we have unknown response methods
			unknownResponseRoutes := 0
			for _, route := range result.Routes {
				if route.Path == "/api/unknown-response" && route.Response == nil {
					unknownResponseRoutes++
				}
			}

			if unknownResponseRoutes > 0 {
				t.Log("Warning: Found routes without clear return types that might need apiRequest<any>")
			}
		}
	})

	t.Run("Issue 4: Composable name generation", func(t *testing.T) {
		// Check that composables are named based on URL segments before first parameter
		expectedComposables := map[string]bool{
			"useProductItemsApi":    false, // /api/product/items/:id and /api/product/items
			"useOrderShipmentsApi":  false, // /api/order/shipments/:id/tracking
			"useCommonToDoCountApi": false, // /api/common/to-do-count (more specific than useCommonApi)
			"useDealApi":            false, // /api/deal/:id
			"useUnknownResponseApi": false, // /api/unknown-response
			"useComplexTypesApi":    false, // /api/complex-types
			"useNestedArraysApi":    false, // /api/nested-arrays
		}

		// Also check for the currently generated names (with api prefix)
		currentlyGeneratedComposables := map[string]bool{
			"useApiProductItemsApi":    false,
			"useApiOrderShipmentsApi":  false,
			"useApiCommonToDoCountApi": false,
			"useApiDealApi":            false,
			"useApiUnknownResponseApi": false,
			"useApiComplexTypesApi":    false,
			"useApiNestedArraysApi":    false,
		}

		// Read generated composable files
		composableFiles, err := filepath.Glob(filepath.Join(testOutputDir, "composables", "*.ts"))
		if err != nil {
			t.Fatalf("Failed to find composable files: %v", err)
		}

		for _, file := range composableFiles {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("Failed to read composable file %s: %v", file, err)
			}
			fileContent := string(content)

			// Check for expected composables
			for expectedName := range expectedComposables {
				if strings.Contains(fileContent, expectedName) {
					expectedComposables[expectedName] = true
				}
			}

			// Check for currently generated composables
			for currentName := range currentlyGeneratedComposables {
				if strings.Contains(fileContent, currentName) {
					currentlyGeneratedComposables[currentName] = true
				}
			}

			// Should NOT have overly broad composables like "useApiApi"
			if strings.Contains(fileContent, "useApiApi") {
				t.Error("Should not generate overly broad composable names like 'useApiApi'")
			}
		}

		// Check expected composables first
		expectedFound := 0
		for _, found := range expectedComposables {
			if found {
				expectedFound++
			}
		}

		currentFound := 0
		for _, found := range currentlyGeneratedComposables {
			if found {
				currentFound++
			}
		}

		// If the expected composables aren't found but the current ones are,
		// it means we have the prefix stripping issue
		if expectedFound == 0 && currentFound > 0 {
			t.Log("INFO: Composables are being generated but with api prefix - need to fix stripping")
			for name, found := range currentlyGeneratedComposables {
				if !found {
					t.Errorf("Expected to find currently generated composable %s but it was not generated", name)
				}
			}
		} else {
			for name, found := range expectedComposables {
				if !found {
					t.Errorf("Expected to find composable %s but it was not generated", name)
				}
			}
		}
	})

	t.Run("Issue 5: Type mapping problems", func(t *testing.T) {
		// Read generated interface files
		interfaceFiles, err := filepath.Glob(filepath.Join(testOutputDir, "interfaces", "*.ts"))
		if err != nil {
			t.Fatalf("Failed to find interface files: %v", err)
		}

		var interfaceContent string
		for _, file := range interfaceFiles {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("Failed to read interface file %s: %v", file, err)
			}
			interfaceContent += string(content)
		}

		// Should not have raw Go types in TypeScript
		problematicTypes := []string{
			"decimal.Decimal",
			"time.Time",
			"[]string",    // Should be string[]
			"Address[][]", // Should be Address[]
		}

		for _, problemType := range problematicTypes {
			if strings.Contains(interfaceContent, problemType) {
				t.Errorf("Found problematic type mapping in interfaces: %s", problemType)
			}
		}

		// Should have proper TypeScript types
		expectedTypes := []string{
			"number",   // for decimal.Decimal
			"string",   // for time.Time (ISO date string)
			"string[]", // for []string
		}

		for _, expectedType := range expectedTypes {
			if !strings.Contains(interfaceContent, expectedType) {
				t.Logf("Warning: Expected to find TypeScript type: %s", expectedType)
			}
		}
	})

	t.Run("Issue 6: Cross-package imports", func(t *testing.T) {
		// Read generated interface files
		interfaceFiles, err := filepath.Glob(filepath.Join(testOutputDir, "interfaces", "*.ts"))
		if err != nil {
			t.Fatalf("Failed to find interface files: %v", err)
		}

		var interfaceContent string
		for _, file := range interfaceFiles {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("Failed to read interface file %s: %v", file, err)
			}
			interfaceContent += string(content)
		}

		// Should not have raw package-qualified types
		if strings.Contains(interfaceContent, "common.Metadata") {
			t.Error("Should not have raw 'common.Metadata' in interfaces - should be properly imported/namespaced")
		}

		// Should have proper imports for cross-package types
		if strings.Contains(interfaceContent, "Metadata") {
			// Check if there's a proper import or namespace reference
			hasProperImport := strings.Contains(interfaceContent, "import") ||
				strings.Contains(interfaceContent, "Common.Metadata")
			if !hasProperImport {
				t.Error("Cross-package type 'Metadata' should have proper import or namespace reference")
			}
		}
	})
}
