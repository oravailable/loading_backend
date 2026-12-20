package api

import (
	"containerships/internal/app/handler"
	"containerships/internal/app/repository"
	"github.com/gin-gonic/gin"
)

func NewServer(repo *repository.Repository) *gin.Engine {
	router := gin.Default()
	configureContainershipsTemplates(router)
	router.Use(func(c *gin.Context) { c.Set("containerships_user_id", uint(1)); c.Next() })
	h := handler.New(repo)
	router.GET("/containerships/feed", h.ContainershipsFeed)
	router.GET("/containerships", h.Containerships)
	router.GET("/containerships/add", h.ContainershipsAdd)
	router.POST("/containerships/draft", h.ContainershipsCreate)
	router.POST("/containerships/publish", h.ContainershipsPublish)
	router.POST("/containerships/delete", h.ContainershipsDelete)
	return router
}
