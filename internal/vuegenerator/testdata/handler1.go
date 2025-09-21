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
