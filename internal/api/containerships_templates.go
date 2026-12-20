package api

import (
	"github.com/gin-gonic/gin"
	"html/template"
	"strings"
)

func configureContainershipsTemplates(r *gin.Engine) {
	r.SetFuncMap(template.FuncMap{"mediaURL": func(value, fallback string) string {
		if strings.HasPrefix(value, "/resources/") {
			return value
		}
		return fallback
	}})
	r.LoadHTMLGlob("templates/containerships_*.html")
	r.Static("/resources", "resources")
}
