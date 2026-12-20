package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"
)

// NewPreviewServer serves the three HTML pages using an in-memory collection.
func NewPreviewServer() *gin.Engine {
	router := gin.Default()
	configureContainershipsTemplates(router)
	router.Static("/photos", "photos")
	var mu sync.Mutex
	type asset struct {
		data        []byte
		contentType string
	}
	type draftEntry struct {
		name         string
		image, video asset
	}
	drafts := map[string]draftEntry{}
	media := map[string]asset{}
	router.GET("/media/:key", func(c *gin.Context) {
		mu.Lock()
		file, ok := media[c.Param("key")]
		mu.Unlock()
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, file.contentType, file.data)
	})
	ships := []Containership{
		{ID: 1, Name: "OOCL Hong Kong", Capacity: 21413, Draft: 16.33, ImageKey: "/photos/containership-1.jpg", ShortDescription: "Контейнеровоз для международных морских перевозок."},
		{ID: 2, Name: "Emma Mærsk", Capacity: 15011, Draft: 16.02, ImageKey: "/photos/containership-2.jpg", ShortDescription: "Контейнеровоз для перевозки грузов между крупными портами."},
		{ID: 3, Name: "CMA CGM Marco Polo", Capacity: 16020, Draft: 16, ImageKey: "/photos/containership-3.jpg", ShortDescription: "Контейнеровоз для океанских перевозок."},
		{ID: 4, Name: "CMA CGM Benjamin Franklin", Capacity: 18000, Draft: 16, ImageKey: "/photos/containership-4.jpg", ShortDescription: "Контейнеровоз на международных линиях."},
		{ID: 5, Name: "CMA CGM Jacques Saadé", Capacity: 23000, Draft: 16, ImageKey: "/photos/containership-5.jpg", ShortDescription: "Контейнеровоз для дальних рейсов."},
		{ID: 6, Name: "Madrid Maersk", Capacity: 20568, Draft: 16.5, ImageKey: "/photos/containership-6.jpg", ShortDescription: "Контейнеровоз для межконтинентальных перевозок."},
		{ID: 7, Name: "HMM Algeciras", Capacity: 23964, Draft: 16.52, ImageKey: "/photos/containership-7.jpg", ShortDescription: "Контейнеровоз для перевозки стандартных контейнеров."},
	}
	router.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/containerships/feed") })
	router.GET("/containerships", func(c *gin.Context) {
		min, max, err := capacityRange(c)
		if err != nil {
			c.String(400, err.Error())
			return
		}
		data := ContainershipsPageData{MinCapacity: min, MaxCapacity: max, ReadOnly: true}
		mu.Lock()
		for _, s := range ships {
			if s.Capacity >= min && s.Capacity <= max {
				data.Containerships = append(data.Containerships, s)
			}
		}
		mu.Unlock()
		c.HTML(200, "containerships_grid.html", data)
	})
	router.GET("/containerships/feed", func(c *gin.Context) {
		min, max, err := capacityRange(c)
		if err != nil {
			c.String(400, err.Error())
			return
		}
		id := int64(0)
		if raw := c.Query("id"); raw != "" {
			id, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				c.String(400, "Неверный ID")
				return
			}
		}
		data := ContainershipsPageData{MinCapacity: min, MaxCapacity: max, ReadOnly: true}
		mu.Lock()
		eligible := make([]Containership, 0)
		for _, s := range ships {
			if s.Capacity >= min && s.Capacity <= max {
				eligible = append(eligible, s)
			}
		}
		index := 0
		if id > 0 {
			for i, s := range eligible {
				if s.ID == id {
					index = i
					break
				}
			}
			if c.Query("next") == "true" && len(eligible) > 0 {
				index = (index + 1) % len(eligible)
			}
		}
		if len(eligible) > 0 {
			data.Containership = &eligible[index]
			data.HasNext = true
		}
		mu.Unlock()
		c.HTML(200, "containerships_feed.html", data)
	})
	router.GET("/containerships/add", func(c *gin.Context) {
		c.HTML(200, "containerships_add.html", ContainershipsPageData{})
	})
	router.POST("/containerships/add", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 40<<20)
		if err := c.Request.ParseMultipartForm(8 << 20); err != nil {
			c.String(400, "Некорректная форма")
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		name := c.PostForm("name")
		if name == "" || len([]rune(name)) > 150 {
			c.String(400, "Укажите название")
			return
		}
		entry := draftEntry{name: name}
		for _, field := range []string{"image", "video"} {
			file, _, err := c.Request.FormFile(field)
			if err == http.ErrMissingFile {
				continue
			}
			if err != nil {
				c.String(400, "Ошибка чтения файла")
				return
			}
			data, err := io.ReadAll(file)
			file.Close()
			if err != nil || len(data) == 0 {
				c.String(400, "Пустой или повреждённый файл")
				return
			}
			kind := http.DetectContentType(data)
			if field == "image" {
				if kind != "image/jpeg" && kind != "image/png" && kind != "image/webp" {
					c.String(400, "Выберите JPEG, PNG или WebP")
					return
				}
				entry.image = asset{data, kind}
			} else {
				if kind != "video/mp4" && kind != "video/webm" {
					c.String(400, "Выберите MP4 или WebM")
					return
				}
				entry.video = asset{data, kind}
			}
		}
		key := make([]byte, 16)
		if _, err := rand.Read(key); err != nil {
			c.Status(500)
			return
		}
		token := hex.EncodeToString(key)
		mu.Lock()
		drafts[token] = entry
		mu.Unlock()
		c.HTML(200, "containerships_add.html", ContainershipsPageData{DraftToken: token, Containership: &Containership{Name: name}})
	})
	router.POST("/containerships/publish", func(c *gin.Context) {
		capacity, e1 := strconv.ParseInt(c.PostForm("capacity"), 10, 64)
		draft, e2 := strconv.ParseFloat(c.PostForm("draft"), 64)
		token, description := c.PostForm("draft_token"), c.PostForm("short_description")
		if e1 != nil || e2 != nil || capacity < 1 || capacity > 100000 || draft <= 0 || draft > 30 || description == "" {
			c.String(400, "Проверьте название, описание, вместимость и осадку")
			return
		}
		mu.Lock()
		entry, ok := drafts[token]
		if !ok {
			mu.Unlock()
			c.String(400, "Черновик не найден")
			return
		}
		id := int64(len(ships) + 1)
		ship := Containership{ID: id, Name: entry.name, Capacity: capacity, Draft: draft, ShortDescription: description}
		if len(entry.image.data) > 0 {
			key := fmt.Sprintf("%d-image", id)
			media[key] = entry.image
			ship.ImageKey = "/media/" + key
		}
		if len(entry.video.data) > 0 {
			key := fmt.Sprintf("%d-video", id)
			media[key] = entry.video
			ship.VideoKey = "/media/" + key
		}
		ships = append(ships, ship)
		delete(drafts, token)
		mu.Unlock()
		c.Redirect(http.StatusSeeOther, fmt.Sprintf("/containerships/feed?id=%d", id))
	})
	return router
}
