package api

import (
	"containerships/internal/app/handler"
	"containerships/internal/app/repository"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

func NewPreviewServer() *gin.Engine {
	router := gin.Default()
	configureContainershipsTemplates(router)
	// Each containership owns a separate collection of user IDs who liked it.
	type entry struct {
		ship  repository.Containership
		likes []int64
	}
	names := []string{"MSC Aurora", "One Spirit", "One Triumph", "Atlantic Carrier", "Northern Star", "Blue Horizon", "Ocean Pioneer"}
	capacities := []int64{12000, 15000, 18000, 8000, 15000, 10000, 12000}
	shipTypes := []string{"New Panamax", "New Panamax", "ULCV", "Post-Panamax", "New Panamax", "Post-Panamax", "New Panamax"}
	drafts := []float64{12.5, 13.2, 14, 11.8, 15.1, 12.8, 13.7}
	collection := make([]entry, 0, 9)
	for i, name := range names {
		media := []string{"msc-aurora", "one-spirit", "one-triumph"}[i%3]
		collection = append(collection, entry{repository.Containership{ID: int64(i + 1), Name: name, ShipType: shipTypes[i], Status: repository.StatusPublished, Capacity: capacities[i], Draft: drafts[i], ImageURL: "http://localhost:9000/ships/" + media + ".jpg", VideoURL: "http://localhost:9000/ships/" + media + ".mp4", ShortDescription: "Контейнеровоз для перевозки контейнерных грузов морем. Вместимость указана в TEU — эквиваленте двадцатифутового контейнера. Осадка характеризует глубину погружения судна в воду."}, []int64{1, 2, int64(i + 3)}})
	}
	collection = append(collection, entry{ship: repository.Containership{ID: 8, Name: "Новый контейнеровоз", ShipType: "Post-Panamax", Status: repository.StatusDraft}}, entry{ship: repository.Containership{ID: 9, Name: "Удалённый контейнеровоз", ShipType: "Post-Panamax", Status: repository.StatusDeleted}})
	rangeValues := func(c *gin.Context) (int64, int64, bool) {
		a, b, ok := readCapacityFilter(c)
		if b == 0 && c.Query("maxCapacity") == "" {
			b = 100000
		}
		return a, b, ok
	}
	feed := func(c *gin.Context) {
		min, max, ok := rangeValues(c)
		if !ok {
			return
		}
		id := int64(0)
		if c.Param("id") != "" {
			var err error
			id, err = strconv.ParseInt(c.Param("id"), 10, 64)
			if err != nil || id <= 0 {
				c.String(400, "Неверный ID")
				return
			}
		}
		data := handler.ContainershipsPageData{MinCapacity: min, MaxCapacity: max, ReadOnly: true}
		found := id == 0
		for _, item := range collection {
			if item.ship.ID == id && item.ship.Status == repository.StatusPublished {
				found = true
			}
		}
		eligible := make([]entry, 0, len(collection))
		for _, item := range collection {
			if item.ship.Status == repository.StatusPublished && item.ship.Capacity >= min && item.ship.Capacity <= max {
				eligible = append(eligible, item)
			}
		}
		var selected *entry
		if id > 0 && c.Query("next") != "true" {
			for i := range collection {
				if collection[i].ship.ID == id && collection[i].ship.Status == repository.StatusPublished {
					selected = &collection[i]
					break
				}
			}
		} else {
			for i := range eligible {
				if eligible[i].ship.ID > id {
					selected = &eligible[i]
					break
				}
			}
			if selected == nil && len(eligible) > 0 {
				selected = &eligible[0]
			}
		}
		if selected != nil {
			data.Containership = &selected.ship
			data.LikeCount = int64(len(selected.likes))
			data.HasNext = len(eligible) > 0
		}
		if !found {
			c.String(404, "Контейнеровоз не найден")
			return
		}
		c.HTML(200, "containerships_feed.html", data)
	}
	router.GET("/", func(c *gin.Context) { c.Redirect(http.StatusTemporaryRedirect, "/containerships/feed") })
	router.GET("/containerships/feed", feed)
	router.GET("/containerships/feed/:id", feed)
	router.GET("/containerships", func(c *gin.Context) {
		min, max, ok := rangeValues(c)
		if !ok {
			return
		}
		data := handler.ContainershipsPageData{MinCapacity: min, MaxCapacity: max, ReadOnly: true}
		for _, item := range collection {
			ship := item.ship
			if ship.Status == repository.StatusPublished && ship.Capacity >= min && ship.Capacity <= max {
				ship.LikeCount = int64(len(item.likes))
				data.Containerships = append(data.Containerships, ship)
			}
		}
		c.HTML(200, "containerships_grid.html", data)
	})
	router.GET("/containerships/add", func(c *gin.Context) {
		for _, item := range collection {
			if item.ship.Status == repository.StatusDraft {
				c.HTML(200, "containerships_add.html", handler.ContainershipsPageData{Containership: &item.ship, ReadOnly: true})
				return
			}
		}
	})
	return router
}
