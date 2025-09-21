package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	"github.com/zanmato/gin-analyzer/internal/vuegenerator/testdata/common"
)

// Test types with various problematic scenarios

// NestedArray demonstrates double array nesting issue
type NestedArray struct {
	Addresses [][]Address `json:"addresses"`
}

// Address for testing nested arrays
type Address struct {
	Street string `json:"street"`
	City   string `json:"city"`
}

// ComplexTypes demonstrates various type mapping issues
type ComplexTypes struct {
	DecimalField  decimal.Decimal   `json:"decimal_field"`
	TimeField     time.Time         `json:"time_field"`
	SliceField    []string          `json:"slice_field"`
	CommonMeta    common.Metadata   `json:"common_meta"`
}

func Router() *gin.Engine {
	r := gin.Default()

	// ISSUE 1: Unknown handler methods - these should show proper names
	r.GET("/api/common/to-do-count", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"count": 5})
	})

	// ISSUE 4: Composable naming - should use path segments before first parameter
	r.GET("/api/product/items/:id", ProductItemShow)
	r.POST("/api/product/items", ProductItemCreate)
	r.GET("/api/order/shipments/:id/tracking", OrderShipmentTracking)

	// ISSUE 2: Anonymous variables in responses (should use handler name)
	r.GET("/api/deal/:id", func(c *gin.Context) {
		// This should create ShowResponse, not just "d" or anonymous
		d := gin.H{
			"id":     c.Param("id"),
			"title":  "Sample Deal",
			"amount": 1000.50,
		}
		c.JSON(http.StatusOK, d)
	})

	// ISSUE 3: Methods without detectable return types (should use apiRequest<any>)
	r.POST("/api/unknown-response", func(c *gin.Context) {
		// No clear return type - should default to any
		result := processUnknownData()
		c.JSON(http.StatusOK, result)
	})

	// ISSUE 5: Complex type mapping
	r.GET("/api/complex-types", func(c *gin.Context) {
		response := ComplexTypes{
			DecimalField: decimal.NewFromFloat(123.45),
			TimeField:    time.Now(),
			SliceField:   []string{"a", "b", "c"},
			CommonMeta:   common.Metadata{},
		}
		c.JSON(http.StatusOK, response)
	})

	// ISSUE 5: Nested array issue
	r.GET("/api/nested-arrays", func(c *gin.Context) {
		response := NestedArray{
			Addresses: [][]Address{
				{{Street: "123 Main", City: "NYC"}},
			},
		}
		c.JSON(http.StatusOK, response)
	})

	return r
}

func ProductItemShow(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"id":   c.Param("id"),
		"name": "Product Item",
		"sku":  "PI-123",
	})
}

func ProductItemCreate(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
		SKU  string `json:"sku"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":   "new-id",
		"name": req.Name,
		"sku":  req.SKU,
	})
}

func OrderShipmentTracking(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"shipment_id": c.Param("id"),
		"status":      "in-transit",
		"location":    "Distribution Center",
	})
}

func processUnknownData() interface{} {
	// This simulates a function that returns unknown/dynamic data
	return map[string]interface{}{
		"dynamic": true,
		"data":    []interface{}{1, "two", 3.0},
	}
}