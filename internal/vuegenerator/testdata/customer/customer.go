package customer

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Customer represents a customer
type Customer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Email string `json:"email"`
}

// Address represents a customer address
type Address struct {
	Street string `json:"street"`
	City   string `json:"city"`
}

// CreateRequestBody represents the request body for creating a customer
type CreateRequestBody struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func CustomerCreate(c *gin.Context) {
	var req CreateRequestBody
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	
	// Return a Customer struct
	c.JSON(http.StatusOK, Customer{})
}

func CustomerAddress(c *gin.Context) {
	// Return an Address struct
	c.JSON(http.StatusOK, Address{})
}