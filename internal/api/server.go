package api

import (
	"html/template"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"containerships/internal/app/handler"
	"containerships/internal/app/repository"

	"github.com/gin-gonic/gin"
)

func NewServer(repo *repository.Repository) (*gin.Engine, error) {
	router := gin.Default()
	router.SetTrustedProxies(nil)
	auth, err := configureAuth(repo)
	if err != nil {
		return nil, err
	}
	router.GET("/containerships/auth", func(c *gin.Context) {
		c.Redirect(http.StatusSeeOther, "/swagger/index.html#/%D0%9F%D0%BE%D0%BB%D1%8C%D0%B7%D0%BE%D0%B2%D0%B0%D1%82%D0%B5%D0%BB%D0%B8/authenticateContainershipsUser")
	})

	configureContainershipsTemplates(router)

	h := handler.New(repo)
	router.GET("/", func(c *gin.Context) { c.Redirect(http.StatusTemporaryRedirect, "/containerships/feed") })
	router.GET("/containerships/feed", auth.optional, h.ContainershipsFeed)
	router.GET("/containerships/feed/:id", auth.optional, h.ContainershipsFeed)
	router.GET("/containerships", auth.optional, h.Containerships)
	router.GET("/containerships/add", auth.optional, func(c *gin.Context) {
		if identity(c) == 0 {
			c.Redirect(303, "/containerships/auth")
			return
		}
		h.ContainershipsAdd(c)
	})
	// Browser draft creation is registered with the shared upload handler.
	router.POST("/containerships/publish", auth.require, h.ContainershipsPublish)
	router.POST("/containerships/delete", auth.require, h.ContainershipsDelete)

	// HTTP API контейнеровозов.
	registerAPIRoutes(router, repo, auth)
	registerContainershipsSwagger(router)

	router.NoRoute(func(c *gin.Context) {
		if len(c.Request.URL.Path) >= 4 &&
			c.Request.URL.Path[:4] == "/api" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "API-маршрут не найден",
			})
			return
		}
		c.String(http.StatusNotFound, "Страница не найдена")
	})

	return router, nil
}

// Only probe the known local MinIO origin. Cache the result briefly so a missing
// object does not issue a request for every occurrence in a rendered page.
func configureContainershipsTemplates(router *gin.Engine) {
	type cached struct {
		url     string
		expires time.Time
	}
	var mu sync.Mutex
	cache := map[string]cached{}
	client := &http.Client{Timeout: 700 * time.Millisecond, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	router.SetFuncMap(template.FuncMap{"mediaURL": func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		if strings.HasPrefix(value, "/resources/") {
			if _, err := os.Stat(strings.TrimPrefix(value, "/")); err != nil {
				return fallback
			}
			return value
		}
		if strings.HasPrefix(value, "http://localhost:9000/") || strings.HasPrefix(value, "http://127.0.0.1:9000/") {
			mu.Lock()
			previous, ok := cache[value]
			mu.Unlock()
			if ok && time.Now().Before(previous.expires) {
				return previous.url
			}
			result := fallback
			if response, err := client.Head(value); err == nil {
				response.Body.Close()
				if response.StatusCode == 200 {
					result = value
				}
			}
			mu.Lock()
			cache[value] = cached{result, time.Now().Add(15 * time.Second)}
			mu.Unlock()
			return result
		}
		if strings.HasPrefix(value, "/api/media/") {
			return value
		}
		return fallback
	}})
	router.LoadHTMLGlob("templates/containerships_*.html")
	router.Static("/resources", "resources")
}
