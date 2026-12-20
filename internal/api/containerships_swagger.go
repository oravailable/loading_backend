package api

import (
	_ "embed"
	"github.com/gin-gonic/gin"
)

//go:embed containerships_openapi.json
var containershipsOpenAPI []byte

func registerContainershipsSwagger(router *gin.Engine) {
	router.GET("/swagger/openapi.json", func(c *gin.Context) { c.Data(200, "application/json; charset=utf-8", containershipsOpenAPI) })
	router.GET("/swagger/index.html", func(c *gin.Context) {
		c.Data(200, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>containership — Swagger</title><link rel="stylesheet" href="/resources/swagger/swagger-ui.css"></head><body><div id="swagger-ui"></div><script src="/resources/swagger/swagger-ui-bundle.js"></script><script>window.ui=SwaggerUIBundle({url:'/swagger/openapi.json',dom_id:'#swagger-ui',deepLinking:true,persistAuthorization:false,validatorUrl:null,displayRequestDuration:true});</script></body></html>`))
	})
	router.GET("/swagger", func(c *gin.Context) { c.Redirect(307, "/swagger/index.html") })
}
