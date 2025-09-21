package main

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/zanmato/gin-analyzer/internal/vuegenerator/testdata/customer"
)

// EXPECTATION: this should not be exported
type UnusedStruct struct {
	ID string
}

// Product represents a shop product (from handler1.go)
type Product struct {
	ID     string `json:"id"`
	SKU    string `json:"sku"`
	Name   string `json:"name"`
	Yelena RecStructA
}

// NestedProduct contains a product with additional fields
type NestedProduct struct {
	ID           string  `json:"id"`
	InnerProduct Product `json:"inner_product"`
}

// OrderSummary contains cross-package reference
type OrderSummary struct {
	ID       string            `json:"id"`
	Customer customer.Customer `json:"customer"`
	Product  Product           `json:"product"`
}

type RecStructA struct {
	ID string
	B  RecStructB
}

type RecStructB struct {
	ID string
}

type UsedInAnon struct {
	Hello  string
	Status RecStatus
}

type RecStatus uint

const (
	RecStatusActive   RecStatus = 1
	RecStatusInactive RecStatus = 2
)

// ProductStatus enum (from handler1.go)
type ProductStatus int

const (
	ProductStatusActive ProductStatus = iota
	ProductStatusInactive
)

func Router() *gin.Engine {
	r := gin.Default()

	// Root routes
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Hello, World!")
	})
	r.POST("/", Handler)

	// Product routes
	r.GET("/products", ProductIndex)
	r.GET("/products/:id", ProductShow)

	// Customer routes
	r.POST("/customers", customer.CustomerCreate)
	r.GET("/customers/:id/address", customer.CustomerAddress)
	r.GET("/orders/:id", OrderShow)

	// Route groups
	api := r.Group("/api")
	{
		// EXPECTATION: Entire url /api/users
		api.GET("/users", func(c *gin.Context) {
			var query struct {
				Limit int    `form:"limit"`
				Query string `form:"query"`
			}
			if err := c.ShouldBindQuery(&query); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			// EXPECTATION: Should be named GetUsersResponse (gin.H -> handler name + Response)
			c.JSON(http.StatusOK, gin.H{"users": []string{}, "total": 0})
		})

		v1 := api.Group("/v1")
		{
			// EXPECTATION: Entire url /api/v1/posts
			v1.POST("/posts", PostHandler("yolo"))
			v1.GET("/posts/:id", PostShow)
			v1.GET("/posts-complex", PostComplex)
		}
	}

	return r
}

func Handler(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}

	var query struct {
		ID int `form:"id"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := c.BindQuery(&query); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// EXPECTATION: Should be named HandlerResponse (gin.H -> handler name + Response)
	c.JSON(http.StatusOK, gin.H{"message": "Success", "user_id": 123})
}

func ProductIndex(c *gin.Context) {
	// EXPECTATION: Query params from handler1.go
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

	// EXPECTATION: Returns array of Product structs
	c.JSON(http.StatusOK, []Product{})
}

func ProductShow(c *gin.Context) {
	// EXPECTATION: Returns single NestedProduct
	c.JSON(http.StatusOK, NestedProduct{})
}

func PostHandler(_ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Title   string `json:"title"`
			Content string `json:"content"`
		}

		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		// EXPECTATION: Should be named PostHandlerResponse (gin.H -> handler name + Response)
		c.JSON(http.StatusOK, gin.H{"message": "Post created", "id": 42})
	}
}

func PostShow(c *gin.Context) {
	// EXPECTATION: Should be named PostShowResponse (gin.H -> handler name + Response)
	c.JSON(http.StatusOK, gin.H{
		"id":      c.Param("id"),
		"title":   "Sample Post",
		"content": "This is the content",
		"status":  "published",
	})
}

func PostComplex(c *gin.Context) {
	var o struct {
		Animal  string
		Testing []UsedInAnon
	}

	o.Animal = "Dog"
	o.Testing = []UsedInAnon{
		{Hello: "John"},
		{Hello: "Jane"},
	}

	c.JSON(http.StatusOK, o)
}

func OrderShow(c *gin.Context) {
	// EXPECTATION: Returns OrderSummary with cross-package reference
	c.JSON(http.StatusOK, OrderSummary{})
}

func main() {
	router := Router()
	router.Run(":8080")
}
