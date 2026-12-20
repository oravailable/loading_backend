package api

import (
	"errors"
	"github.com/gin-gonic/gin"
	"html/template"
	"strconv"
)

func configureContainershipsTemplates(r *gin.Engine) {
	r.SetFuncMap(template.FuncMap{"mediaURL": func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		return value
	}})
	r.LoadHTMLGlob("templates/*.html")
	r.Static("/resources", "resources")
}
func capacityRange(c *gin.Context) (int64, int64, error) {
	values := [2]int64{0, 100000}
	for i, key := range []string{"minCapacity", "maxCapacity"} {
		if raw := c.Query(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 0 || n > 100000 {
				return 0, 0, errors.New("Укажите целую вместимость от 0 до 100000 TEU")
			}
			values[i] = n
		}
	}
	if values[0] > values[1] {
		return 0, 0, errors.New("Минимум должен быть не больше максимума")
	}
	return values[0], values[1], nil
}
