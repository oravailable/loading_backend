package api

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"containerships/internal/app/auth"
	"containerships/internal/app/repository"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const principalKey = "containerships_user_id"

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Name     string `json:"name"`
}
type authHandlers struct {
	repo   *repository.Repository
	tokens *auth.Service
}

func configureAuth(repo *repository.Repository) (*authHandlers, error) {
	secret, err := auth.LocalSecret()
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(&redis.Options{Addr: envOrDefault("REDIS_ADDR", "127.0.0.1:6379"), Password: envOrDefault("REDIS_PASSWORD", ""), DB: 0, DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, MaxRetries: -1})
	service, err := auth.New(secret, auth.RedisBlacklist{Client: client}, time.Hour)
	if err != nil {
		return nil, err
	}
	return &authHandlers{repo, service}, nil
}
func identity(c *gin.Context) uint { value, _ := c.Get(principalKey); id, _ := value.(uint); return id }
func validLogin(login string) bool {
	if len(login) < 3 || len(login) > 50 {
		return false
	}
	for _, r := range login {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}
func normalizeLogin(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func (h *authHandlers) register(c *gin.Context) {
	var input credentialsRequest
	if c.ContentType() == "text/plain" {
		password, err := io.ReadAll(io.LimitReader(c.Request.Body, 73))
		if err != nil {
			sendError(c, 400, "Не удалось прочитать пароль")
			return
		}
		input.Password = string(password)
	} else if c.ShouldBindJSON(&input) != nil {
		sendError(c, 400, "Введите пароль")
		return
	}
	input.Login = normalizeLogin(input.Login)
	input.Name = strings.TrimSpace(input.Name)
	if len(input.Password) < 8 || len(input.Password) > 72 {
		sendError(c, 400, "Пароль должен содержать от 8 до 72 байт")
		return
	}
	if input.Login == "" {
		input.Login = "creator_" + strings.ToLower(rand.Text())
	}
	if input.Name == "" {
		input.Name = input.Login
	}
	if !validLogin(input.Login) || len([]rune(input.Name)) > 100 {
		sendError(c, 400, "Логин: 3–50 латинских букв, цифр, ._-; имя: до 100 символов")
		return
	}
	if strings.IndexFunc(input.Name, unicode.IsControl) >= 0 {
		sendError(c, 400, "Недопустимое имя")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		sendError(c, 500, "Не удалось обработать пароль")
		return
	}
	user := repository.User{Login: &input.Login, Name: input.Name, PasswordHash: string(hash)}
	if err = h.repo.DB.WithContext(c.Request.Context()).Create(&user).Error; err != nil {
		// PostgreSQL unique-violation, not a pre-check subject to races.
		type sqlError interface{ SQLState() string }
		var state sqlError
		if errors.As(err, &state) && state.SQLState() == "23505" {
			sendError(c, 409, "Логин уже занят")
			return
		}
		sendError(c, 500, "Ошибка регистрации")
		return
	}
	c.JSON(201, apiResponse{Data: gin.H{"id": user.ID, "login": user.Login, "name": user.Name}})
}
func (h *authHandlers) login(c *gin.Context) {
	var input credentialsRequest
	if c.ShouldBindJSON(&input) != nil || len(input.Password) > 72 {
		sendError(c, 400, "Передайте login и password")
		return
	}
	var user repository.User
	err := h.repo.DB.WithContext(c.Request.Context()).Where("login = ?", normalizeLogin(input.Login)).First(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		sendError(c, 500, "Ошибка аутентификации")
		return
	}
	// Always compare a valid hash, including an unknown login.
	hash := user.PasswordHash
	if hash == "" {
		hash = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5xk5gMHJt0b2K.jE7FQfVJYqGZQYzY6"
	}
	passwordErr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password))
	if err != nil || user.PasswordHash == "" || passwordErr != nil {
		sendError(c, 401, "Неверный логин или пароль")
		return
	}
	// Fail closed if Redis cannot check revocation; do not issue unusable JWTs.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	token, claims, err := h.tokens.Issue(user.ID)
	if err != nil {
		sendError(c, 500, "Ошибка создания JWT")
		return
	}
	if _, err = h.tokens.Validate(ctx, token); err != nil {
		sendError(c, 503, "Redis недоступен")
		return
	}
	c.Header("Cache-Control", "no-store")
	// Only Swagger's same-origin browser login opts into signing in to the site.
	origin, originErr := url.Parse(c.GetHeader("Origin"))
	if c.GetHeader("X-Containerships-Browser-Login") == "1" &&
		originErr == nil && origin.Host == c.Request.Host &&
		(origin.Scheme == "http" || origin.Scheme == "https") {
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie("containerships_jwt", token, 3600, "/", "", c.Request.TLS != nil, true)
	}
	sendData(c, gin.H{"access_token": token, "token_type": "Bearer", "expires_in": 3600, "expires_at": claims.ExpiresAt.Time, "user": gin.H{"id": user.ID, "login": user.Login, "name": user.Name}})
}

// Public GETs remain public even if the supplied Authorization header is bad.
func (h *authHandlers) optional(c *gin.Context) {
	raw := auth.Bearer(c.GetHeader("Authorization"))
	if raw == "" {
		raw, _ = c.Cookie("containerships_jwt")
	}
	if raw != "" {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if claims, err := h.tokens.Validate(ctx, raw); err == nil {
			id, _ := strconv.ParseUint(claims.Subject, 10, 32)
			c.Set(principalKey, uint(id))
		}
	}
	c.Next()
}
func (h *authHandlers) require(c *gin.Context) {
	raw := auth.Bearer(c.GetHeader("Authorization"))
	fromCookie := false
	if raw == "" && c.GetHeader("Authorization") == "" {
		raw, _ = c.Cookie("containerships_jwt")
		fromCookie = true
	}
	if raw == "" {
		c.Header("WWW-Authenticate", "Bearer")
		sendError(c, 401, "Требуется JWT в Authorization: Bearer <token>")
		c.Abort()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	claims, err := h.tokens.Validate(ctx, raw)
	if err != nil {
		status := 401
		if errors.Is(err, auth.ErrUnavailable) {
			status = 503
		}
		sendError(c, status, err.Error())
		c.Abort()
		return
	}
	if fromCookie && c.Request.Method != "GET" && c.Request.Method != "HEAD" {
		origin, err := url.Parse(c.GetHeader("Origin"))
		if err != nil || origin.Host != c.Request.Host || origin.Scheme != "http" && origin.Scheme != "https" {
			sendError(c, 403, "Неверный Origin запроса")
			c.Abort()
			return
		}
	}
	id, _ := strconv.ParseUint(claims.Subject, 10, 32)
	var user repository.User
	if err = h.repo.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		status := 503
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = 401
		}
		sendError(c, status, "Пользователь недоступен")
		c.Abort()
		return
	}
	c.Set(principalKey, uint(id))
	c.Set("containerships_claims", claims)
	c.Next()
}
func (h *authHandlers) logout(c *gin.Context) {
	value, _ := c.Get("containerships_claims")
	claims := value.(*auth.Claims)
	if err := h.tokens.Logout(c.Request.Context(), claims); err != nil {
		sendError(c, 503, "Не удалось отозвать JWT в Redis")
		return
	}
	c.SetCookie("containerships_jwt", "", -1, "/", "", false, true)
	sendData(c, gin.H{"logged_out": true})
}
