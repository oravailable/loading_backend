package handler

import (
	"containerships/internal/app/repository"
	"errors"
	"github.com/gin-gonic/gin"
	"math"
	"net/http"
	"strconv"
	"strings"
)

func userID(c *gin.Context) uint {
	value, _ := c.Get("containerships_user_id")
	id, _ := value.(uint)
	return id
}

type Handler struct{ repo *repository.Repository }

func New(repo *repository.Repository) *Handler { return &Handler{repo: repo} }

type ContainershipsPageData struct {
	ReadOnly       bool
	CurrentUserID  uint
	Containership  *repository.Containership
	Containerships []repository.Containership
	MinCapacity    int64
	MaxCapacity    int64
	HasNext        bool
	IsLiked        bool
	LikeCount      int64
	Error          string
}

func capacityRange(c *gin.Context) (int64, int64, error) {
	values := []int64{0, 100000}
	for i, key := range []string{"minCapacity", "maxCapacity"} {
		if raw := c.Query(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 0 || n > 100000 {
				return 0, 0, errors.New("Вместимость должна быть целым числом от 0 до 100000 TEU")
			}
			values[i] = n
		}
	}
	if values[0] > values[1] {
		values[0], values[1] = values[1], values[0]
	}
	return values[0], values[1], nil
}
func (h *Handler) ContainershipsFeed(c *gin.Context) {
	min, max, err := capacityRange(c)
	if err != nil {
		c.String(400, err.Error())
		return
	}
	var ship *repository.Containership
	id, parseErr := strconv.ParseInt(c.Query("id"), 10, 64)
	if c.Query("id") != "" && (parseErr != nil || id <= 0) {
		c.String(400, "Неверный ID контейнеровоза")
		return
	}
	if id > 0 {
		ship, err = h.repo.GetPublishedContainership(c.Request.Context(), id)
		if err == nil && ship == nil {
			c.String(404, "Контейнеровоз не найден")
			return
		}
		if err == nil && c.Query("next") == "true" {
			ship, err = h.repo.GetFeedContainershipAfter(c.Request.Context(), id, min, max)
		}
	} else {
		ship, err = h.repo.GetFeedContainershipAfter(c.Request.Context(), 0, min, max)
	}
	if err != nil {
		c.String(500, "Ошибка загрузки ленты")
		return
	}
	data := ContainershipsPageData{Containership: ship, MinCapacity: min, MaxCapacity: max, CurrentUserID: userID(c), ReadOnly: userID(c) == 0}
	if ship != nil {
		if data.CurrentUserID != 0 {
			data.IsLiked, err = h.repo.IsLiked(c.Request.Context(), data.CurrentUserID, ship.ID)
			if err != nil {
				c.String(500, "Ошибка чтения лайка")
				return
			}
		}
		data.HasNext, err = h.repo.HasFeedContainershipAfter(c.Request.Context(), 0, min, max)
		if err != nil {
			c.String(500, "Ошибка загрузки ленты")
			return
		}
		data.LikeCount, err = h.repo.GetLikeCount(c.Request.Context(), ship.ID)
		if err != nil {
			c.String(500, "Ошибка чтения лайков")
			return
		}
	}
	c.HTML(200, "containerships_feed.html", data)
}
func (h *Handler) Containerships(c *gin.Context) {
	min, max, err := capacityRange(c)
	if err != nil {
		c.String(400, err.Error())
		return
	}
	ships, err := h.repo.GetPublishedContainerships(c.Request.Context(), min, max)
	if err != nil {
		c.String(500, "Ошибка получения контейнеровозов")
		return
	}
	c.HTML(200, "containerships_grid.html", ContainershipsPageData{Containerships: ships, MinCapacity: min, MaxCapacity: max, ReadOnly: userID(c) == 0, CurrentUserID: userID(c)})
}
func (h *Handler) ContainershipsAdd(c *gin.Context) {
	ship, err := h.repo.GetDraft(c.Request.Context(), userID(c))
	if err != nil {
		c.String(500, "Ошибка получения черновика")
		return
	}
	c.HTML(200, "containerships_add.html", ContainershipsPageData{Containership: ship})
}
func (h *Handler) ContainershipsCreate(c *gin.Context) {
	name := strings.TrimSpace(c.PostForm("name"))
	if name == "" || len([]rune(name)) > 150 {
		c.String(400, "Введите название до 150 символов")
		return
	}
	ship := &repository.Containership{
		Name:      name,
		CreatorID: userID(c),
		ImageURL:  "http://localhost:9000/ships/containership-missing.jpg",
		VideoURL:  "http://localhost:9000/ships/containership-missing.mp4",
	}
	if err := h.repo.CreateDraft(c.Request.Context(), ship); err != nil && !errors.Is(err, repository.ErrDraftExists) {
		c.String(500, "Ошибка создания черновика")
		return
	}
	c.Redirect(http.StatusSeeOther, "/containerships/add")
}
func (h *Handler) ContainershipsPublish(c *gin.Context) {
	ship, err := h.repo.GetDraft(c.Request.Context(), userID(c))
	if err != nil {
		c.String(500, "Ошибка получения черновика")
		return
	}
	if ship == nil {
		c.String(404, "Черновик не найден")
		return
	}
	description := strings.TrimSpace(c.PostForm("short_description"))
	shipType := strings.TrimSpace(c.PostForm("ship_type"))
	capacity, capErr := strconv.ParseInt(c.PostForm("capacity"), 10, 64)
	draft, draftErr := strconv.ParseFloat(c.PostForm("draft"), 64)
	if len([]rune(shipType)) > 80 || capErr != nil || draftErr != nil || capacity <= 0 || capacity > 100000 || draft <= 0 || draft > 30 || math.IsNaN(draft) || math.IsInf(draft, 0) || description == "" || len([]rune(description)) > 500 {
		ship.ShipType = shipType
		ship.ShortDescription = description
		ship.Capacity = capacity
		ship.Draft = draft
		c.HTML(400, "containerships_add.html", ContainershipsPageData{Containership: ship, Error: "Заполните описание (до 500 символов), вместимость (1–100000 TEU) и осадку (0–30 м)."})
		return
	}
	err = h.repo.PublishContainership(c.Request.Context(), ship.ID, userID(c), description, capacity, draft, shipType)
	if err != nil {
		c.String(500, "Ошибка публикации контейнеровоза")
		return
	}
	c.Redirect(http.StatusSeeOther, "/containerships")
}
func (h *Handler) ContainershipsDelete(c *gin.Context) {
	id, err := strconv.ParseInt(c.PostForm("id"), 10, 64)
	if err != nil || id <= 0 {
		c.String(400, "Неверный ID контейнеровоза")
		return
	}
	if err = h.repo.DeleteContainershipSQL(c.Request.Context(), id, userID(c)); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.String(404, "Опубликованный контейнеровоз не найден")
			return
		}
		c.String(500, "Ошибка удаления контейнеровоза")
		return
	}
	c.Redirect(http.StatusSeeOther, "/containerships")
}
