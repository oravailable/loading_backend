package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode"

	"containerships/internal/app/repository"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const principalKey = "containerships_user_id"
const fixedCreatorID uint = 1

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type authHandlers struct{ repo *repository.Repository }

func configureAuth(repo *repository.Repository) (*authHandlers, error) {
	return &authHandlers{repo: repo}, nil
}

// currentCreator is the single source of identity for this local demonstration.
func currentCreator() uint { return fixedCreatorID }

func identity(c *gin.Context) uint {
	value, _ := c.Get(principalKey)
	id, _ := value.(uint)
	return id
}

func (h *authHandlers) optional(c *gin.Context) {
	c.Set(principalKey, currentCreator())
	c.Next()
}

func (h *authHandlers) require(c *gin.Context) { h.optional(c) }

func (h *authHandlers) login(c *gin.Context) {
	sendData(c, gin.H{"creator_id": currentCreator(), "mode": "fixed_creator"})
}

func (h *authHandlers) logout(c *gin.Context) {
	sendData(c, gin.H{"mode": "fixed_creator"})
}

func (h *authHandlers) browserLogin(c *gin.Context) {
	c.Redirect(http.StatusSeeOther, "/containerships/add")
}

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
	if c.ShouldBindJSON(&input) != nil {
		sendError(c, 400, "Передайте login, password и name")
		return
	}
	input.Login = normalizeLogin(input.Login)
	input.Name = strings.TrimSpace(input.Name)
	if !validLogin(input.Login) || len(input.Password) < 8 || len(input.Password) > 72 || len([]rune(input.Name)) > 100 || input.Name == "" {
		sendError(c, 400, "Логин: 3–50 латинских букв, цифр, ._-; пароль: 8–72 байта; имя: 1–100 символов")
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
