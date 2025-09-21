package parser

import (
	"path/filepath"
	"testing"
)

func TestProjectParserWithRouter1(t *testing.T) {
	// Set up paths
	routerFile := filepath.Join("testdata", "router1.go")
	projectRoot := "testdata" // Use testdata as project root for this test

	// Create project parser
	parser := NewProjectParser(routerFile, projectRoot)

	// Parse the project
	result, err := parser.Parse()
	if err != nil {
		t.Fatalf("Failed to parse project: %v", err)
	}

	// Verify we found the expected routes
	expectedRoutes := []struct {
		method      string
		path        string
		handler     string
		routeGroups []string
	}{
		{"GET", "/", "anonymous", []string{}},
		{"POST", "/", "Handler", []string{}},
		{"GET", "/api/users", "anonymous", []string{"api"}},
		{"POST", "/api/v1/posts", "PostHandler", []string{"api", "v1"}},
	}

	if len(result.Routes) != len(expectedRoutes) {
		t.Errorf("Expected %d routes, got %d", len(expectedRoutes), len(result.Routes))
		for i, route := range result.Routes {
			t.Logf("Route %d: %s %s -> %s (groups: %v)", i, route.Method, route.Path, route.Handler, route.RouteGroups)
		}
	}

	// Check each route
	for i, expected := range expectedRoutes {
		if i >= len(result.Routes) {
			t.Errorf("Missing route %d: %s %s", i, expected.method, expected.path)
			continue
		}

		route := result.Routes[i]

		if route.Method != expected.method {
			t.Errorf("Route %d: expected method %s, got %s", i, expected.method, route.Method)
		}

		if route.Path != expected.path {
			t.Errorf("Route %d: expected path %s, got %s", i, expected.path, route.Path)
		}

		if route.Handler != expected.handler {
			t.Errorf("Route %d: expected handler %s, got %s", i, expected.handler, route.Handler)
		}

		if len(route.RouteGroups) != len(expected.routeGroups) {
			t.Errorf("Route %d: expected %d route groups, got %d", i, len(expected.routeGroups), len(route.RouteGroups))
		} else {
			for j, expectedGroup := range expected.routeGroups {
				if route.RouteGroups[j] != expectedGroup {
					t.Errorf("Route %d: expected route group %d to be %s, got %s", i, j, expectedGroup, route.RouteGroups[j])
				}
			}
		}
	}

	// Test specific route details
	t.Run("POST / Handler analysis", func(t *testing.T) {
		var postRootRoute *Route
		for _, route := range result.Routes {
			if route.Method == "POST" && route.Path == "/" && route.Handler == "Handler" {
				postRootRoute = &route
				break
			}
		}

		if postRootRoute == nil {
			t.Fatal("Could not find POST / Handler route")
		}

		// Check that we found the handler function
		if postRootRoute.HandlerFunc == nil {
			t.Error("Expected handler function to be found and parsed")
		} else {
			if postRootRoute.HandlerFunc.Name != "Handler" {
				t.Errorf("Expected handler function name 'Handler', got '%s'", postRootRoute.HandlerFunc.Name)
			}
		}

		// Check request body analysis
		if postRootRoute.RequestBody == nil {
			t.Error("Expected request body type to be found")
		} else {
			if postRootRoute.RequestBody.Anonymous != true {
				t.Errorf("Expected anonymous request body struct, got named: %v", postRootRoute.RequestBody.Anonymous)
			}

			// Check for the Name field
			nameFieldFound := false
			for _, field := range postRootRoute.RequestBody.Fields {
				if field.Name == "Name" && field.Type == "string" {
					nameFieldFound = true
					if field.JsonName != "name" {
						t.Errorf("Expected json name 'name', got '%s'", field.JsonName)
					}
					break
				}
			}
			if !nameFieldFound {
				t.Error("Expected to find 'Name' field in request body")
			}
		}

		// Check query params analysis
		if postRootRoute.QueryParams == nil {
			t.Error("Expected query params type to be found")
		} else {
			// Check for the ID field
			idFieldFound := false
			for _, field := range postRootRoute.QueryParams.Fields {
				if field.Name == "ID" && field.Type == "int" {
					idFieldFound = true
					if field.FormName != "id" {
						t.Errorf("Expected form name 'id', got '%s'", field.FormName)
					}
					break
				}
			}
			if !idFieldFound {
				t.Error("Expected to find 'ID' field in query params")
			}
		}
	})

	t.Run("POST /api/v1/posts PostHandler analysis", func(t *testing.T) {
		var postRoute *Route
		for _, route := range result.Routes {
			if route.Method == "POST" && route.Path == "/api/v1/posts" && route.Handler == "PostHandler" {
				postRoute = &route
				break
			}
		}

		if postRoute == nil {
			t.Fatal("Could not find POST /api/v1/posts PostHandler route")
		}

		// Check route groups
		expectedGroups := []string{"api", "v1"}
		if len(postRoute.RouteGroups) != len(expectedGroups) {
			t.Errorf("Expected %d route groups, got %d", len(expectedGroups), len(postRoute.RouteGroups))
		} else {
			for i, expected := range expectedGroups {
				if postRoute.RouteGroups[i] != expected {
					t.Errorf("Expected route group %d to be %s, got %s", i, expected, postRoute.RouteGroups[i])
				}
			}
		}

		// Check request body
		if postRoute.RequestBody == nil {
			t.Error("Expected request body type to be found")
		} else {
			// Check for Title and Content fields
			expectedFields := map[string]string{
				"Title":   "string",
				"Content": "string",
			}

			for fieldName, expectedType := range expectedFields {
				fieldFound := false
				for _, field := range postRoute.RequestBody.Fields {
					if field.Name == fieldName {
						fieldFound = true
						if field.Type != expectedType {
							t.Errorf("Expected field %s to have type %s, got %s", fieldName, expectedType, field.Type)
						}
						break
					}
				}
				if !fieldFound {
					t.Errorf("Expected to find field %s in request body", fieldName)
				}
			}
		}

		// Check response
		if postRoute.Response == nil {
			t.Error("Expected response type to be found")
		} else {
			if postRoute.Response.Name != "PostHandlerResponse" {
				t.Errorf("Expected response type 'PostHandlerResponse', got '%s'", postRoute.Response.Name)
			}
		}
	})

	t.Run("Route groups verification", func(t *testing.T) {
		// Check that we have the expected route groups
		expectedRouteGroups := map[string]string{
			"api": "/api",
			"v1":  "/api/v1", // nested group should have full prefix
		}

		for varName, expectedPrefix := range expectedRouteGroups {
			found := false
			for _, group := range result.RouteGroups {
				if group.Variable == varName {
					found = true
					if group.FullPrefix != expectedPrefix {
						t.Errorf("Route group %s: expected full prefix %s, got %s", varName, expectedPrefix, group.FullPrefix)
					}
					break
				}
			}
			if !found {
				t.Errorf("Expected to find route group with variable name %s", varName)
			}
		}
	})

	t.Run("Handler functions collection", func(t *testing.T) {
		// Check that we found the expected handler functions
		expectedHandlers := []string{"Handler", "PostHandler"}

		for _, expectedHandler := range expectedHandlers {
			found := false
			for _, handlerFunc := range result.HandlerFunctions {
				if handlerFunc.Name == expectedHandler {
					found = true
					if handlerFunc.Anonymous {
						t.Errorf("Handler %s should not be anonymous", expectedHandler)
					}
					break
				}
			}
			if !found {
				t.Errorf("Expected to find handler function %s", expectedHandler)
			}
		}
	})

	t.Run("Type collection and enum detection", func(t *testing.T) {
		// Check that we found the expected types including enums
		expectedTypes := map[string]bool{
			"Product":       false, // should be a struct
			"NestedProduct": false, // should be a struct
			"ProductStatus": true,  // should be an enum
		}

		for typeName, shouldBeEnum := range expectedTypes {
			found := false
			for _, responseType := range result.ResponseTypes {
				if responseType.Name == typeName {
					found = true
					if responseType.IsEnum != shouldBeEnum {
						if shouldBeEnum {
							t.Errorf("Type %s should be detected as enum but wasn't", typeName)
						} else {
							t.Errorf("Type %s should not be detected as enum but was", typeName)
						}
					}
					if shouldBeEnum && len(responseType.EnumValues) == 0 {
						t.Errorf("Enum %s should have enum values but doesn't", typeName)
					}
					break
				}
			}
			if !found {
				t.Errorf("Expected to find type %s in project types", typeName)
			}
		}

		// Specifically check ProductStatus enum values
		for _, responseType := range result.ResponseTypes {
			if responseType.Name == "ProductStatus" && responseType.IsEnum {
				expectedEnumValues := []string{"ProductStatusActive", "ProductStatusInactive"}
				if len(responseType.EnumValues) != len(expectedEnumValues) {
					t.Errorf("ProductStatus enum: expected %d values, got %d", len(expectedEnumValues), len(responseType.EnumValues))
				}
				for i, expectedValue := range expectedEnumValues {
					if i < len(responseType.EnumValues) && responseType.EnumValues[i].Name != expectedValue {
						t.Errorf("ProductStatus enum value %d: expected %s, got %s", i, expectedValue, responseType.EnumValues[i].Name)
					}
				}
				break
			}
		}
	})
}

// TestProjectParserEdgeCases tests edge cases and error conditions
func TestProjectParserEdgeCases(t *testing.T) {
	t.Run("Non-existent router file", func(t *testing.T) {
		parser := NewProjectParser("non-existent.go", "testdata")
		_, err := parser.Parse()
		if err == nil {
			t.Error("Expected error for non-existent router file")
		}
	})

	t.Run("Non-existent project root", func(t *testing.T) {
		routerFile := filepath.Join("testdata", "router1.go")
		parser := NewProjectParser(routerFile, "non-existent-dir")
		_, err := parser.Parse()
		if err == nil {
			t.Error("Expected error for non-existent project root")
		}
	})
}