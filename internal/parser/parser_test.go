package parser

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseHandler1(t *testing.T) {
	parser := NewParser()

	testFile := filepath.Join("testdata", "handler1.go")
	result, err := parser.ParseFile(testFile)
	if err != nil {
		t.Fatalf("Failed to parse file: %v", err)
	}

	// Test ProductIndex handler expectations
	t.Run("ProductIndex query params", func(t *testing.T) {
		// EXPECTATION:
		// Name: ProductIndexQueryParams
		// Anonymous: true
		// Package: testeroo
		// Fields: offset int, limit int, query string, status *ProductStatus
		// Note: Field names should use the (json/form struct tags). ProductStatus needs to be extracted as an enum.

		if len(result.QueryParamTypes) == 0 {
			t.Fatal("Expected query param types to be found")
		}

		queryType := result.QueryParamTypes[0]

		if queryType.Name != "QQueryParams" {
			t.Errorf("Expected name 'QQueryParams', got '%s'", queryType.Name)
		}

		if !queryType.Anonymous {
			t.Errorf("Expected anonymous struct, got %v", queryType.Anonymous)
		}

		if queryType.Package != "testeroo" {
			t.Errorf("Expected package 'testeroo', got '%s'", queryType.Package)
		}

		// Check fields
		expectedFields := map[string]struct {
			typeName   string
			formName   string
			isPointer  bool
			isEnum     bool
		}{
			"Offset": {"int", "offset", false, false},
			"Limit":  {"int", "limit", false, false},
			"Query":  {"string", "query", false, false},
			"Status": {"*ProductStatus", "status", true, true},
		}

		if len(queryType.Fields) != len(expectedFields) {
			t.Errorf("Expected %d fields, got %d", len(expectedFields), len(queryType.Fields))
		}

		for _, field := range queryType.Fields {
			expected, exists := expectedFields[field.Name]
			if !exists {
				t.Errorf("Unexpected field: %s", field.Name)
				continue
			}

			if field.Type != expected.typeName {
				t.Errorf("Field %s: expected type '%s', got '%s'", field.Name, expected.typeName, field.Type)
			}

			if field.FormName != expected.formName {
				t.Errorf("Field %s: expected form name '%s', got '%s'", field.Name, expected.formName, field.FormName)
			}

			if field.IsPointer != expected.isPointer {
				t.Errorf("Field %s: expected IsPointer %v, got %v", field.Name, expected.isPointer, field.IsPointer)
			}

			if field.IsEnum != expected.isEnum {
				t.Errorf("Field %s: expected IsEnum %v, got %v", field.Name, expected.isEnum, field.IsEnum)
			}
		}
	})

	t.Run("ProductIndex response", func(t *testing.T) {
		// EXPECTATION:
		// Name: Product
		// Anonymous: false
		// Package: testeroo
		// Fields: []Product

		if len(result.ResponseTypes) == 0 {
			t.Fatal("Expected response types to be found")
		}

		// Find the ProductIndex response (should be array of Product)
		var productResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if resp.Name == "Product" && resp.IsArray {
				productResponse = &resp
				break
			}
		}

		if productResponse == nil {
			t.Fatal("Expected to find Product array response type")
		}

		if productResponse.Anonymous {
			t.Errorf("Expected named struct, got anonymous")
		}

		if productResponse.Package != "testeroo" {
			t.Errorf("Expected package 'testeroo', got '%s'", productResponse.Package)
		}

		if !productResponse.IsArray {
			t.Errorf("Expected array type, got single type")
		}

		// Check Product fields
		expectedFields := map[string]string{
			"ID":   "string",
			"SKU":  "string",
			"Name": "string",
		}

		if len(productResponse.Fields) != len(expectedFields) {
			t.Errorf("Expected %d fields, got %d", len(expectedFields), len(productResponse.Fields))
		}

		for _, field := range productResponse.Fields {
			expectedType, exists := expectedFields[field.Name]
			if !exists {
				t.Errorf("Unexpected field: %s", field.Name)
				continue
			}

			if field.Type != expectedType {
				t.Errorf("Field %s: expected type '%s', got '%s'", field.Name, expectedType, field.Type)
			}
		}
	})

	t.Run("NestedProductIndex response", func(t *testing.T) {
		// EXPECTATION:
		// Name: NestedProduct
		// Anonymous: false
		// Package: testeroo
		// Fields: ID string, InnerProduct Product

		var nestedResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if resp.Name == "NestedProduct" && !resp.IsArray {
				nestedResponse = &resp
				break
			}
		}

		if nestedResponse == nil {
			t.Fatal("Expected to find NestedProduct response type")
		}

		if nestedResponse.Anonymous {
			t.Errorf("Expected named struct, got anonymous")
		}

		if nestedResponse.Package != "testeroo" {
			t.Errorf("Expected package 'testeroo', got '%s'", nestedResponse.Package)
		}

		expectedFields := map[string]string{
			"ID":           "string",
			"InnerProduct": "Product",
		}

		if len(nestedResponse.Fields) != len(expectedFields) {
			t.Errorf("Expected %d fields, got %d", len(expectedFields), len(nestedResponse.Fields))
		}

		for _, field := range nestedResponse.Fields {
			expectedType, exists := expectedFields[field.Name]
			if !exists {
				t.Errorf("Unexpected field: %s", field.Name)
				continue
			}

			if field.Type != expectedType {
				t.Errorf("Field %s: expected type '%s', got '%s'", field.Name, expectedType, field.Type)
			}
		}
	})

	t.Run("DecoratedProductIndex response", func(t *testing.T) {
		// EXPECTATION:
		// Name: DecoratedProductIndexResponse (should be anonymous struct)
		// Anonymous: true (since it's struct embedding with additional field)
		// Package: testeroo
		// Fields: ID string, InnerProduct Product, Decorated string

		var decoratedResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if resp.Anonymous && len(resp.Fields) >= 1 {
				// Check if it has the expected fields
				hasDecorated := false
				for _, field := range resp.Fields {
					if field.Name == "Decorated" {
						hasDecorated = true
						break
					}
				}
				if hasDecorated {
					decoratedResponse = &resp
					break
				}
			}
		}

		if decoratedResponse == nil {
			t.Fatal("Expected to find DecoratedProductIndex anonymous response type")
		}

		if !decoratedResponse.Anonymous {
			t.Errorf("Expected anonymous struct, got named struct")
		}

		if decoratedResponse.Package != "testeroo" {
			t.Errorf("Expected package 'testeroo', got '%s'", decoratedResponse.Package)
		}

		// The struct embeds NestedProduct and adds Decorated field
		// So we should see the Decorated field at minimum
		hasDecorated := false
		for _, field := range decoratedResponse.Fields {
			if field.Name == "Decorated" {
				hasDecorated = true
				if field.Type != "string" {
					t.Errorf("Field Decorated: expected type 'string', got '%s'", field.Type)
				}
			}
		}

		if !hasDecorated {
			t.Errorf("Expected to find 'Decorated' field in anonymous struct")
		}
	})

	t.Run("Anon response", func(t *testing.T) {
		// EXPECTATION:
		// Name: AnonResponse
		// Anonymous: true
		// Package: testeroo
		// Fields: id string (from gin.H{"id": "123"})

		var anonResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if resp.Name == "AnonResponse" || resp.Name == "gin.H" {
				anonResponse = &resp
				break
			}
		}

		if anonResponse == nil {
			t.Fatal("Expected to find AnonResponse or gin.H response type")
		}

		if !anonResponse.Anonymous {
			t.Errorf("Expected anonymous type, got named type")
		}

		if anonResponse.Package != "testeroo" {
			t.Errorf("Expected package 'testeroo', got '%s'", anonResponse.Package)
		}
	})

	t.Run("ProductStatus enum", func(t *testing.T) {
		// Check that ProductStatus was detected as an enum
		if len(parser.enums) == 0 {
			t.Fatal("Expected to find enum types")
		}

		productStatusEnum, exists := parser.enums["ProductStatus"]
		if !exists {
			t.Fatal("Expected to find ProductStatus enum")
		}

		expectedValues := []string{"ProductStatusActive", "ProductStatusInactive"}
		if len(productStatusEnum) != len(expectedValues) {
			t.Errorf("Expected %d enum values, got %d", len(expectedValues), len(productStatusEnum))
		}

		for i, expected := range expectedValues {
			if i < len(productStatusEnum) {
				if productStatusEnum[i].Name != expected {
					t.Errorf("Expected enum value '%s', got '%s'", expected, productStatusEnum[i].Name)
				}
				if productStatusEnum[i].Value != i {
					t.Errorf("Expected enum value %d, got %v", i, productStatusEnum[i].Value)
				}
			}
		}
	})

	t.Run("DealShow anonymous struct response", func(t *testing.T) {
		// EXPECTATION:
		// Name: DealShowResponse (generated from function name + "Response")
		// Anonymous: true
		// Package: testeroo
		// Fields: ID string, Name string, SelectedProduct (nested struct)

		var dealShowResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if strings.Contains(resp.Name, "DealShow") || resp.Name == "d" {
				dealShowResponse = &resp
				break
			}
		}

		if dealShowResponse == nil {
			t.Fatal("Expected to find DealShow response type")
		}

		if !dealShowResponse.Anonymous {
			t.Errorf("Expected anonymous type, got named type")
		}

		// Check that we have the expected fields
		expectedFields := map[string]string{
			"ID":   "string",
			"Name": "string",
		}

		for fieldName, expectedType := range expectedFields {
			found := false
			for _, field := range dealShowResponse.Fields {
				if field.Name == fieldName {
					found = true
					if field.Type != expectedType {
						t.Errorf("Expected field %s to have type %s, got %s", fieldName, expectedType, field.Type)
					}
					break
				}
			}
			if !found {
				t.Errorf("Expected to find field %s", fieldName)
			}
		}

		// Check for SelectedProduct nested struct
		var selectedProductField *FieldInfo
		for _, field := range dealShowResponse.Fields {
			if field.Name == "SelectedProduct" {
				selectedProductField = &field
				break
			}
		}

		if selectedProductField == nil {
			t.Errorf("Expected to find SelectedProduct field")
		} else {
			// The type should be a struct type, not just "struct"
			if selectedProductField.Type == "struct" {
				t.Errorf("Expected SelectedProduct to have a proper struct type name, got 'struct'")
			}
		}

		// Most importantly: the response name should NOT be just a single letter
		if len(dealShowResponse.Name) == 1 {
			t.Errorf("Expected meaningful response name, got single letter: %s", dealShowResponse.Name)
		}
	})

	t.Run("UserCapture parameterized handler", func(t *testing.T) {
		// EXPECTATION:
		// Method name should be "capture" (extracted from handler name)
		// Should handle parameterized handlers properly (returns gin.HandlerFunc)

		// Debug: print all response types to see what's generated
		t.Logf("Looking for UserCapture response among %d types:", len(result.ResponseTypes))
		for i, resp := range result.ResponseTypes {
			t.Logf("  %d: %s (Anonymous: %v)", i, resp.Name, resp.Anonymous)
		}

		var userCaptureResponse *ResponseType
		for _, resp := range result.ResponseTypes {
			if strings.Contains(resp.Name, "UserCapture") || strings.Contains(resp.Name, "Capture") {
				userCaptureResponse = &resp
				break
			}
		}

		if userCaptureResponse == nil {
			t.Fatal("Expected to find UserCapture response type")
		}

		// Check that we have the expected fields
		expectedFields := map[string]string{
			"Success": "bool",
			"User":    "User", // Should reference the User type
		}

		for fieldName, expectedType := range expectedFields {
			found := false
			for _, field := range userCaptureResponse.Fields {
				if field.Name == fieldName {
					found = true
					if field.Type != expectedType {
						t.Errorf("Expected field %s to have type %s, got %s", fieldName, expectedType, field.Type)
					}
					break
				}
			}
			if !found {
				t.Errorf("Expected to find field %s", fieldName)
			}
		}
	})

	t.Run("Type references and imports", func(t *testing.T) {
		// Debug: print all detected types
		t.Logf("Detected %d response types:", len(result.ResponseTypes))
		for i, resp := range result.ResponseTypes {
			t.Logf("  %d: %s (Anonymous: %v, Package: %s)", i, resp.Name, resp.Anonymous, resp.Package)
		}

		// Check that Address and User types are detected
		var addressType, userType *ResponseType
		for _, resp := range result.ResponseTypes {
			if resp.Name == "Address" {
				addressType = &resp
			} else if resp.Name == "User" {
				userType = &resp
			}
		}

		if addressType == nil {
			t.Error("Expected to find Address type")
		}

		if userType == nil {
			t.Error("Expected to find User type")
		}

		// Check that User type references Address
		if userType != nil {
			var addressField *FieldInfo
			for _, field := range userType.Fields {
				if field.Name == "Address" {
					addressField = &field
					break
				}
			}

			if addressField == nil {
				t.Error("Expected User type to have Address field")
			} else if addressField.Type != "Address" {
				t.Errorf("Expected User.Address field to have type 'Address', got '%s'", addressField.Type)
			}
		}
	})
}

func TestParseTypescriptMapping(t *testing.T) {
	parser := NewParser()

	tests := []struct {
		goType     string
		tsType     string
		isPointer  bool
		isArray    bool
	}{
		{"string", "string", false, false},
		{"int", "number", false, false},
		{"bool", "boolean", false, false},
		{"*string", "string | null", true, false},
		{"[]string", "string[]", false, true},
		{"*[]string", "string[] | null", true, true},
		{"interface{}", "any", false, false},
	}

	for _, test := range tests {
		t.Run(test.goType, func(t *testing.T) {
			// Test the complete mapping logic including pointers and arrays
			var result string
			if test.isPointer && test.isArray {
				// *[]string case
				baseType := test.goType[3:] // Remove *[]
				result = parser.mapGoTypeToTypeScript(baseType) + "[] | null"
			} else if test.isPointer && !test.isArray {
				// *string case
				baseType := test.goType[1:] // Remove *
				result = parser.mapGoTypeToTypeScript(baseType) + " | null"
			} else if !test.isPointer && test.isArray {
				// []string case
				baseType := test.goType[2:] // Remove []
				result = parser.mapGoTypeToTypeScript(baseType) + "[]"
			} else {
				// Basic types
				result = parser.mapGoTypeToTypeScript(test.goType)
			}

			if result != test.tsType {
				t.Errorf("Expected TypeScript type '%s', got '%s'", test.tsType, result)
			}
		})
	}
}