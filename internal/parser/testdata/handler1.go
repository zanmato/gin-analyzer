//go:build ignore

package testeroo

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Product represents a shop product.
type Product struct {
	ID   string
	SKU  string
	Name string
}

type NestedProduct struct {
	ID           string
	InnerProduct Product
}

type ProductStatus int

const (
	ProductStatusActive ProductStatus = iota
	ProductStatusInactive
)

func ProductIndex(c *gin.Context) {
	// EXPECTATION:
	// Name: ProductIndexQueryParams
	// Anonymous: true
	// Package: testeroo
	// Fields: offset int, limit int, query string, status *ProductStatus
	// Note: Field names should use the (json/form struct tags). ProductStatus needs to be extracted as an enum.
	q := struct {
		Offset int            `form:"offset"`
		Limit  int            `form:"limit"`
		Query  string         `form:"query"`
		Status *ProductStatus `form:"status"`
	}{}

	if err := c.ShouldBindQuery(&q); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// EXPECTATION:
	// Name: Product
	// Anonymous: false
	// Package: testeroo
	// Fields: []Product
	c.JSON(http.StatusOK, []Product{})
}

func NestedProductIndex(c *gin.Context) {
	// EXPECTATION:
	// Name: NestedProduct
	// Anonymous: false
	// Package: testeroo
	// Fields: ID string, InnerProduct Product
	c.JSON(http.StatusOK, NestedProduct{})
}

func DecoratedProductIndex(c *gin.Context) {
	// EXPECTATION:
	// Name: DecoratedProductIndexResponse
	// Anonymous: false
	// Package: testeroo
	// Fields: ID string, InnerProduct Product, Decorated string
	c.JSON(http.StatusOK, struct {
		NestedProduct
		Decorated string
	}{})
}

func Anon(c *gin.Context) {
	// EXPECTATION:
	// Name: AnonResponse
	// Anonymous: true
	// Package: testeroo
	// Fields: id string
	c.JSON(http.StatusOK, gin.H{"id": "123"})
}

func DealShow(c *gin.Context) {
	// EXPECTATION:
	// Name: DealShowResponse (generated from function name + "Response")
	// Anonymous: true
	// Package: testeroo
	// Fields: ID string, Name string, SelectedProduct (nested struct with ID string, Name string, ThumbURL *string)
	var d struct {
		ID   string
		Name string
		SelectedProduct struct {
			ID       string
			Name     string
			ThumbURL *string
		}
	}

	c.JSON(http.StatusOK, d)
}

// Address represents an address - this should be imported by other interfaces
type Address struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	Country string `json:"country"`
}

// User represents a user with an address reference
type User struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Address Address `json:"address"` // Reference to Address type
}

func UserCapture(serviceLocator *ServiceLocator) gin.HandlerFunc {
	// EXPECTATION:
	// Method name should be "capture" (from handler name extraction)
	// Should handle parameterized handlers properly
	return func(c *gin.Context) {
		var response struct {
			Success bool `json:"success"`
			User    User `json:"user"` // Reference to User type
		}
		c.JSON(http.StatusOK, response)
	}
}

// ServiceLocator is a dependency injection container
type ServiceLocator struct {
	Database string
}
