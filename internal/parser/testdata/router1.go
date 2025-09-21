package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func Router() *gin.Engine {
	r := gin.Default()
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Hello, World!")
	})
	r.POST("/", Handler)

	// Route groups
	api := r.Group("/api")
	{
		// EXPECTATION: Entire url /api/users
		api.GET("/users", func(c *gin.Context) {
			var query struct {
				Limit int `form:"limit"`
			}
			if err := c.ShouldBindQuery(&query); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"users": []string{}})
		})

		v1 := api.Group("/v1")
		{
			// EXPECTATION: Entire url /api/v1/posts
			v1.POST("/posts", PostHandler)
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

	c.String(http.StatusOK, "Hello, World!")
}

func PostHandler(c *gin.Context) {
	var req struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Post created"})
}

func main() {
	router := Router()
	router.Run(":8080")
}
