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
		c.Data(200, "text/html; charset=utf-8", []byte(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><title>containership — Swagger</title>
<link rel="stylesheet" href="/resources/swagger/swagger-ui.css"></head>
<body>
<div class="swagger-ui"><div class="wrapper">
  <p>Для входа выполните POST /api/users/auth. Для защищённых запросов Swagger вставьте access_token через Authorize.</p>
  <p><a href="/containerships">Каталог</a> · <a href="/containerships/add">Добавление контейнеровоза</a></p>
</div></div>
<div id="swagger-ui"></div>
<script src="/resources/swagger/swagger-ui-bundle.js"></script>
<script>
window.ui = SwaggerUIBundle({
  url: "/swagger/openapi.json",
  dom_id: "#swagger-ui",
  deepLinking: true,
  persistAuthorization: false,
  validatorUrl: null,
  displayRequestDuration: true,
  requestInterceptor(request) {
    const target = new URL(request.url, window.location.href);
    if (target.origin === window.location.origin && target.pathname.startsWith("/api/")) {
      if (request.method === "POST" && target.pathname === "/api/users/auth") {
        request.headers["X-Containerships-Browser-Login"] = "1";
        request.credentials = "same-origin";
      } else {
        request.credentials = "omit";
      }
    }
    return request;
  }
});
</script></body></html>`))
	})
	router.GET("/swagger", func(c *gin.Context) { c.Redirect(307, "/swagger/index.html") })
}
