package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"containerships/internal/app/repository"

	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type mediaStore struct {
	client *minio.Client
	bucket string
}

type apiResponse struct {
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
}

func sendError(c *gin.Context, status int, message string) {
	c.JSON(status, apiResponse{Error: message})
}

func sendData(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, apiResponse{Data: data})
}

func envOrDefault(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func newMediaStore() (*mediaStore, error) {
	endpoint := envOrDefault("MINIO_ENDPOINT", "127.0.0.1:9000")
	accessKey := envOrDefault("MINIO_ROOT_USER", "admin")
	secretKey := envOrDefault("MINIO_ROOT_PASSWORD", "supersecretpassword")
	bucket := envOrDefault("MINIO_BUCKET", "containerships")

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
	})
	if err != nil {
		return nil, fmt.Errorf("создание клиента MinIO: %w", err)
	}

	store := &mediaStore{
		client: client,
		bucket: bucket,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("проверка bucket MinIO: %w", err)
	}

	if !exists {
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("создание bucket MinIO: %w", err)
		}
	}

	return store, nil
}

func (m *mediaStore) upload(
	ctx context.Context,
	c *gin.Context,
	field string,
	allowedExtensions map[string]bool,
) (string, error) {
	file, header, err := c.Request.FormFile(field)
	if err != nil {
		if c.Request.URL.Path == "/containerships/draft" && (errors.Is(err, http.ErrMissingFile) || c.ContentType() != "multipart/form-data") {
			if field == "image" {
				return "/resources/icons/default.svg", nil
			}
			return "/resources/media/containerships-default.mp4", nil
		}
		return "", fmt.Errorf("поле %q обязательно", field)
	}
	defer file.Close()

	if header.Size <= 0 {
		return "", fmt.Errorf("файл %q пустой", field)
	}

	if header.Size > 50*1024*1024 {
		return "", fmt.Errorf("файл %q больше 50 МБ", field)
	}

	ext := strings.ToLower(filepath.Ext(filepath.Base(header.Filename)))
	if !allowedExtensions[ext] {
		return "", fmt.Errorf("недопустимый формат файла %q", field)
	}

	// Имя файла создаёт сервер, а не клиент.
	objectName := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)

	prefix := make([]byte, 512)
	count, readErr := io.ReadFull(file, prefix)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return "", readErr
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	contentType := http.DetectContentType(prefix[:count])
	allowedImage := map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}
	allowedVideo := map[string]bool{"video/mp4": true, "video/webm": true, "video/quicktime": true}
	if field == "image" && !allowedImage[contentType] || field == "video" && !allowedVideo[contentType] {
		return "", fmt.Errorf("содержимое файла %q не соответствует поддерживаемому медиаформату", field)
	}

	_, err = m.client.PutObject(
		ctx,
		m.bucket,
		objectName,
		file,
		header.Size,
		minio.PutObjectOptions{
			ContentType: contentType,
		},
	)
	if err != nil {
		return "", fmt.Errorf("загрузка %q в MinIO: %w", field, err)
	}

	return objectName, nil
}

func (m *mediaStore) stream(c *gin.Context, objectName string) {
	if objectName == "" || filepath.Base(objectName) != objectName {
		sendError(c, http.StatusBadRequest, "Некорректное имя файла")
		return
	}

	obj, err := m.client.GetObject(
		c.Request.Context(),
		m.bucket,
		objectName,
		minio.GetObjectOptions{},
	)
	if err != nil {
		sendError(c, http.StatusNotFound, "Файл не найден")
		return
	}
	defer obj.Close()

	info, err := obj.Stat()
	if err != nil {
		sendError(c, http.StatusNotFound, "Файл не найден")
		return
	}

	c.Header("Content-Type", info.ContentType)
	c.Header("Cache-Control", "public, max-age=3600")
	c.DataFromReader(
		http.StatusOK,
		info.Size,
		info.ContentType,
		obj,
		nil,
	)
}

// The first step accepts name plus the image and video files read by media.upload.
// The four business fields belong to publishRequest, after the draft is created.
type createContainershipRequest struct {
	Name string `form:"name"`
}

type publishRequest struct {
	ShipType         *string                                 `json:"ship_type" binding:"omitempty,max=80"`
	ShortDescription string                                  `json:"short_description"`
	Capacity         int64                                   `json:"capacity"`
	Draft            float64                                 `json:"draft"`
	Attributes       []repository.ContainershipAttributeView `json:"attributes"`
}

type likeRequest struct {
	Liked int `json:"liked"`
}

func limitContainershipsUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 105*1024*1024)
	c.Next()
}

func registerAPIRoutes(router *gin.Engine, repo *repository.Repository, auth *authHandlers) {
	media, mediaErr := newMediaStore()

	api := router.Group("/api")
	api.Use(limitContainershipsUpload)
	api.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 105*1024*1024)
		c.Next()
	})
	api.Use(auth.optional)
	api.POST("/users/register", auth.register)
	api.POST("/users/auth", auth.login)
	api.POST("/users/logout", auth.require, auth.logout)

	// 1. GET: опубликованные суда с фильтром вместимости.
	api.GET("/containerships", func(c *gin.Context) {
		minCapacity, maxCapacity, ok := readCapacityFilter(c)
		if !ok {
			return
		}

		containerships, err := repo.GetPublishedContainerships(
			c.Request.Context(),
			minCapacity,
			maxCapacity,
		)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось получить список судов")
			return
		}

		type item struct {
			repository.Containership
			IsCreator int `json:"is_creator"`
		}

		result := make([]item, 0, len(containerships))
		for _, containership := range containerships {
			result = append(result, item{
				Containership: containership,
				IsCreator:     boolInt(containership.CreatorID == identity(c)),
			})
		}

		sendData(c, result)
	})

	// 2. GET: лента. ?next=true возвращает следующую карточку.

	api.GET("/containerships/feed", func(c *gin.Context) {
		minCapacity, maxCapacity, ok := readCapacityFilter(c)
		if !ok {
			return
		}

		afterID := int64(0)
		if c.Query("next") == "true" {
			var parseErr error
			afterID, parseErr = strconv.ParseInt(c.Query("id"), 10, 64)
			if parseErr != nil || afterID <= 0 {
				sendError(c, 400, "Для следующей карточки передайте id")
				return
			}
		}

		var containership *repository.Containership
		var err error
		if value := c.Query("id"); value != "" {
			id, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil || id <= 0 {
				sendError(c, 400, "Неверный id")
				return
			}
			containership, err = repo.GetPublishedContainership(c.Request.Context(), id)
			if err == nil && containership == nil {
				sendError(c, 404, "Опубликованный контейнеровоз не найден")
				return
			}
			if err == nil && c.Query("next") == "true" {
				containership, err = repo.GetFeedContainershipAfter(c.Request.Context(), id, minCapacity, maxCapacity)
			}
		} else {
			containership, err = repo.GetFeedContainershipAfter(c.Request.Context(), afterID, minCapacity, maxCapacity)
		}

		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось загрузить ленту")
			return
		}

		if containership == nil {
			sendData(c, gin.H{
				"containership": nil,
				"has_next":      false,
			})
			return
		}

		liked, err := repo.IsLiked(
			c.Request.Context(),
			identity(c),
			containership.ID,
		)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось проверить лайк")
			return
		}

		likeCount, err := repo.GetLikeCount(c.Request.Context(), containership.ID)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось получить количество лайков")
			return
		}

		hasNext, err := repo.HasFeedContainershipAfter(
			c.Request.Context(),
			0,
			minCapacity,
			maxCapacity,
		)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось проверить следующую карточку")
			return
		}

		sendData(c, gin.H{
			"containership": containership,
			"is_liked":      boolInt(liked),
			"like_count":    likeCount,
			"has_next":      hasNext,
		})
	})

	// 3. GET: черновик текущего пользователя, без ID в запросе.
	api.GET("/containerships/draft", auth.require, func(c *gin.Context) {
		draft, err := repo.GetDraft(c.Request.Context(), identity(c))
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось получить черновик")
			return
		}

		sendData(c, draft)
	})

	// 4. POST: создать черновик, загрузив фото и видео через multipart/form-data.
	createDraft := func(c *gin.Context) {
		if mediaErr != nil || media == nil {
			sendError(
				c,
				http.StatusServiceUnavailable,
				"MinIO недоступен; проверьте Docker и настройки подключения",
			)
			return
		}

		var input createContainershipRequest
		if err := c.ShouldBind(&input); err != nil {
			sendError(c, http.StatusBadRequest, "Проверьте поля формы")
			return
		}
		for field := range c.Request.PostForm {
			if field != "name" {
				sendError(c, http.StatusBadRequest, "Перед «Далее» передаются только название, файл фото и файл видео")
				return
			}
		}
		if c.Request.MultipartForm != nil {
			for field := range c.Request.MultipartForm.File {
				if field != "image" && field != "video" {
					sendError(c, http.StatusBadRequest, "Допустимы только файлы image и video")
					return
				}
			}
		}

		input.Name = strings.TrimSpace(input.Name)

		if input.Name == "" || len([]rune(input.Name)) > 150 {
			sendError(c, http.StatusBadRequest, "Название обязательно, не более 150 символов")
			return
		}

		draft, err := repo.GetDraft(c.Request.Context(), identity(c))
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось проверить черновик")
			return
		}
		if draft != nil {
			sendError(c, http.StatusConflict, "У пользователя уже есть черновик")
			return
		}

		imageName, err := media.upload(
			c.Request.Context(),
			c,
			"image",
			map[string]bool{
				".jpg":  true,
				".jpeg": true,
				".png":  true,
				".webp": true,
			},
		)
		if err != nil {
			sendError(c, http.StatusBadRequest, err.Error())
			return
		}

		keepMedia := false
		videoName := ""
		defer func() {
			if !keepMedia {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if !strings.HasPrefix(imageName, "/resources/") {
					_ = media.client.RemoveObject(ctx, media.bucket, imageName, minio.RemoveObjectOptions{})
				}
				if videoName != "" && !strings.HasPrefix(videoName, "/resources/") {
					_ = media.client.RemoveObject(ctx, media.bucket, videoName, minio.RemoveObjectOptions{})
				}
			}
		}()
		videoName, err = media.upload(
			c.Request.Context(),
			c,
			"video",
			map[string]bool{
				".mp4":  true,
				".mov":  true,
				".webm": true,
			},
		)
		if err != nil {
			sendError(c, http.StatusBadRequest, err.Error())
			return
		}

		containership := &repository.Containership{
			Name:      input.Name,
			Status:    repository.StatusDraft,
			ImageURL:  mediaPath(imageName),
			VideoURL:  mediaPath(videoName),
			CreatorID: identity(c),
		}

		if err := repo.CreateDraft(c.Request.Context(), containership); err != nil {
			if errors.Is(err, repository.ErrDraftExists) {
				sendError(c, http.StatusConflict, "У пользователя уже есть черновик")
				return
			}

			sendError(c, http.StatusInternalServerError, "Не удалось создать черновик")
			return
		}

		keepMedia = true
		if c.Request.URL.Path == "/containerships/draft" {
			c.Redirect(http.StatusSeeOther, "/containerships/add")
			return
		}
		c.JSON(http.StatusCreated, apiResponse{Data: containership})
	}
	api.POST("/containerships", auth.require, createDraft)
	router.POST("/containerships/draft", auth.require, limitContainershipsUpload, createDraft)

	// 5. PUT: публикация черновика текущего пользователя.
	api.PUT("/containerships/publish", auth.require, func(c *gin.Context) {
		var input publishRequest
		if err := c.ShouldBindJSON(&input); err != nil {
			sendError(c, http.StatusBadRequest, "Передайте JSON с параметрами публикации")
			return
		}

		draft, err := repo.GetDraft(c.Request.Context(), identity(c))
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось найти черновик")
			return
		}
		if draft == nil {
			sendError(c, http.StatusNotFound, "Черновик не найден")
			return
		}

		shipType := draft.ShipType
		if input.ShipType != nil {
			shipType = *input.ShipType
		}
		err = repo.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			transactionRepo := &repository.Repository{DB: tx}
			if err := transactionRepo.PublishContainership(c.Request.Context(), draft.ID, identity(c), input.ShortDescription, input.Capacity, input.Draft, shipType); err != nil {
				return err
			}
			if err := transactionRepo.SyncContainershipAttributes(c.Request.Context(), draft.ID); err != nil {
				return err
			}
			attributes := input.Attributes
			if shipType != "" {
				attributes = append(attributes, repository.ContainershipAttributeView{Name: "Тип контейнеровоза", Value: shipType})
			}
			return transactionRepo.SaveContainershipAttributes(c.Request.Context(), draft.ID, attributes)
		})
		if err != nil {
			sendError(c, http.StatusBadRequest, err.Error())
			return
		}

		published, err := repo.GetPublishedContainership(
			c.Request.Context(),
			draft.ID,
		)
		if err != nil || published == nil {
			sendError(c, http.StatusInternalServerError, "Не удалось перечитать опубликованную запись")
			return
		}

		sendData(c, published)
	})

	// 6. DELETE: логическое удаление своего опубликованного судна.
	api.DELETE("/containerships/:id", auth.require, func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			sendError(c, http.StatusBadRequest, "Некорректный ID")
			return
		}

		result := repo.DB.WithContext(c.Request.Context()).
			Model(&repository.Containership{}).
			Where(
				"id = ? AND creator_id = ? AND status = ?",
				id,
				identity(c),
				repository.StatusPublished,
			).
			Update("status", repository.StatusDeleted)

		if result.Error != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось удалить судно")
			return
		}
		if result.RowsAffected == 0 {
			sendError(c, http.StatusNotFound, "Судно не найдено или не принадлежит текущему пользователю")
			return
		}

		sendData(c, gin.H{
			"deleted": true,
			"id":      id,
		})
	})

	// 7. POST: поставить или убрать лайк.
	api.POST("/containerships/:id/like", auth.require, func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			sendError(c, http.StatusBadRequest, "Некорректный ID")
			return
		}

		var input likeRequest
		if err := c.ShouldBindJSON(&input); err != nil ||
			(input.Liked != 0 && input.Liked != 1) {
			sendError(c, http.StatusBadRequest, "Поле liked должно быть 0 или 1")
			return
		}

		containership, err := repo.GetPublishedContainership(c.Request.Context(), id)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Ошибка базы данных")
			return
		}
		if containership == nil {
			sendError(c, http.StatusNotFound, "Опубликованное судно не найдено")
			return
		}

		if input.Liked == 1 {
			like := repository.Like{
				UserID:          int64(identity(c)),
				ContainershipID: id,
			}

			err = repo.DB.WithContext(c.Request.Context()).
				Clauses(clause.OnConflict{DoNothing: true}).
				Create(&like).Error
		} else {
			err = repo.DB.WithContext(c.Request.Context()).
				Where(
					"user_id = ? AND containership_id = ?",
					identity(c),
					id,
				).
				Delete(&repository.Like{}).Error
		}

		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось изменить лайк")
			return
		}

		count, err := repo.GetLikeCount(c.Request.Context(), id)
		if err != nil {
			sendError(c, http.StatusInternalServerError, "Не удалось посчитать лайки")
			return
		}

		sendData(c, gin.H{
			"liked":      input.Liked,
			"like_count": count,
		})
	})

	// Выдача файлов из приватного bucket MinIO через API.
	api.GET("/media/:name", func(c *gin.Context) {
		if mediaErr != nil || media == nil {
			sendError(c, http.StatusServiceUnavailable, "MinIO недоступен")
			return
		}

		media.stream(c, c.Param("name"))
	})
}

func readCapacityFilter(c *gin.Context) (int64, int64, bool) {
	minCapacity, err := parseOptionalInt(c.Query("minCapacity"))
	if err != nil {
		sendError(c, http.StatusBadRequest, "minCapacity должен быть целым числом")
		return 0, 0, false
	}

	maxText := c.Query("maxCapacity")
	if maxText == "" {
		maxText = "100000"
	}
	maxCapacity, err := parseOptionalInt(maxText)
	if err != nil {
		sendError(c, http.StatusBadRequest, "maxCapacity должен быть целым числом")
		return 0, 0, false
	}

	if minCapacity < 0 || maxCapacity < 0 {
		sendError(c, http.StatusBadRequest, "Фильтры не могут быть отрицательными")
		return 0, 0, false
	}

	if minCapacity > 0 && maxCapacity > 0 && minCapacity > maxCapacity {
		minCapacity, maxCapacity = maxCapacity, minCapacity
	}

	return minCapacity, maxCapacity, true
}

func parseOptionalInt(value string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}

	return strconv.ParseInt(value, 10, 64)
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func mediaPath(name string) string {
	if strings.HasPrefix(name, "/resources/") {
		return name
	}
	return "/api/media/" + name
}
