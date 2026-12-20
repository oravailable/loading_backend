package api

import (
	"bytes"
	"containerships/internal/app/repository"
	"encoding/json"
	"fmt"
	"github.com/alicebob/miniredis/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in database test: use a separate integration database, never the
// user's normal DATABASE_DSN. Redis is test-only miniredis, not a production fallback.
func TestAuthorizationWorkflow(t *testing.T) {
	dsn := os.Getenv("CONTAINERSHIPS_TEST_DSN")
	if dsn == "" {
		t.Skip("set CONTAINERSHIPS_TEST_DSN to an isolated PostgreSQL database")
	}
	old, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	cache := miniredis.RunT(t)
	t.Setenv("REDIS_ADDR", cache.Addr())
	t.Setenv("JWT_SECRET", strings.Repeat("test-only-key-", 4))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, _ := db.DB()
	defer connection.Close()
	repo, err := repository.NewRepository(db)
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewServer(repo)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var reader io.Reader
		if body != nil {
			data, _ := json.Marshal(body)
			reader = bytes.NewReader(data)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	decode := func(w *httptest.ResponseRecorder) map[string]any {
		var payload struct{ Data map[string]any }
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(w.Body.String())
		}
		return payload.Data
	}

	// The API must wrap within the selected capacity range, not to an unrelated ship.
	var listing struct{ Data []repository.Containership }
	wList := call("GET", "/api/containerships", "", nil)
	if err := json.Unmarshal(wList.Body.Bytes(), &listing); err != nil || len(listing.Data) == 0 {
		t.Fatal("carousel fixtures missing")
	}
	for _, filter := range []string{"", fmt.Sprintf("&minCapacity=%d&maxCapacity=%d", listing.Data[0].Capacity, listing.Data[0].Capacity)} {
		var eligible []repository.Containership
		for _, ship := range listing.Data {
			if filter == "" || ship.Capacity == listing.Data[0].Capacity {
				eligible = append(eligible, ship)
			}
		}
		last, first := eligible[len(eligible)-1].ID, eligible[0].ID
		w := call("GET", fmt.Sprintf("/api/containerships/feed?id=%d&next=true%s", last, filter), "", nil)
		data := decode(w)
		if w.Code != 200 || data["has_next"] != true || data["containership"].(map[string]any)["id"] != float64(first) {
			t.Fatal("API carousel failed", w.Body.String())
		}
	}
	password := "Containership-Test-2026!"
	login := fmt.Sprintf("integration_%d", time.Now().UnixNano())
	registration := map[string]any{"login": login, "password": password, "name": "Проверка авторизации"}
	w := call("POST", "/api/users/register", "", registration)
	if w.Code != 201 {
		t.Fatal("register", w.Code, w.Body.String())
	}
	userID := int64(decode(w)["id"].(float64))
	defer db.Exec("DELETE FROM containership_likes WHERE user_id = ?", userID)
	defer func() {
		db.Exec("DELETE FROM containership_attribute_values WHERE containership_id IN (SELECT id FROM containerships WHERE creator_id = ?)", userID)
		db.Exec("DELETE FROM containerships WHERE creator_id = ?", userID)
	}()
	// Keep the isolated test account for inspecting password hashes after the test.
	if w = call("POST", "/api/users/register", "", registration); w.Code != 409 {
		t.Fatal("duplicate registration", w.Code)
	}
	if w = call("POST", "/api/users/auth", "", map[string]string{"login": login, "password": "wrong"}); w.Code != 401 {
		t.Fatal("wrong password", w.Code)
	}
	w = call("POST", "/api/users/auth", "", map[string]string{"login": login, "password": password})
	if w.Code != 200 {
		t.Fatal("login", w.Code, w.Body.String())
	}
	token := decode(w)["access_token"].(string)
	publication := map[string]any{"short_description": "Проверка прав создателя", "capacity": 22000, "draft": 14.5, "ship_type": "Post-Panamax", "creator_id": 1}
	for _, path := range []string{"/api/containerships", "/api/containerships/feed"} {
		for _, value := range []string{"", "broken.jwt", token} {
			if w = call("GET", path, value, nil); w.Code != 200 {
				t.Fatal("public read depends on token", path, w.Code)
			}
		}
	}
	if w = call("PUT", "/api/containerships/publish", "", publication); w.Code != 401 {
		t.Fatal("guest published", w.Code)
	}
	if w = call("POST", "/containerships/draft", "", nil); w.Code != 401 {
		t.Fatal("SSR write bypass", w.Code)
	}
	if w = call("PUT", "/api/containerships/publish", token, publication); w.Code != 404 {
		t.Fatal("missing own draft", w.Code)
	}

	// The first step asks for the name and media. Vessel details follow in the draft.
	w = call("GET", "/containerships/add", token, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="image"`) || !strings.Contains(w.Body.String(), `name="video"`) || strings.Contains(w.Body.String(), `name="capacity"`) || strings.Contains(w.Body.String(), `name="draft"`) {
		t.Fatal("first step must contain name, image and video only")
	}
	createBrowserDraft := func(form string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/containerships/draft", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for _, values := range []string{"&capacity=-1&draft=12", "&capacity=9000&draft=NaN", "&capacity=9000&draft=31", "&capacity=9000&draft=11.25", "&creator_id=1"} {
		if w = createBrowserDraft("name=BrowserDraft" + values); w.Code != 400 {
			t.Fatal("invalid draft accepted", values, w.Code)
		}
	}
	w = createBrowserDraft("name=BrowserDraft")
	if w.Code != 303 {
		t.Fatal("browser draft", w.Code, w.Body.String())
	}
	w = call("GET", "/api/containerships/draft", token, nil)
	if data := decode(w); data["capacity"] != float64(0) || data["draft"] != float64(0) {
		t.Fatal("business fields must be empty before publication", w.Body.String())
	}
	w = call("GET", "/containerships/add", token, nil)
	if !strings.Contains(w.Body.String(), `name="capacity"`) || !strings.Contains(w.Body.String(), `name="draft"`) || !strings.Contains(w.Body.String(), `name="ship_type"`) || !strings.Contains(w.Body.String(), `name="short_description"`) {
		t.Fatal("publication form must expose the four business fields")
	}
	if err := db.Where("creator_id = ? AND status = ?", userID, repository.StatusDraft).Delete(&repository.Containership{}).Error; err != nil {
		t.Fatal(err)
	}
	// Use real local media through the public object-storage service.
	photo, err := http.Get("http://127.0.0.1:9000/ships/msc-aurora.jpg")
	if err != nil {
		t.Fatal(err)
	}
	photoData, _ := io.ReadAll(photo.Body)
	photo.Body.Close()
	if photo.StatusCode != 200 {
		t.Fatal("MinIO fixture absent")
	}
	videoData, err := os.ReadFile(filepath.Join("resources", "media", "containerships-default.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("name", "Проверочный контейнеровоз")
	part, _ := form.CreateFormFile("image", "containership.jpg")
	part.Write(photoData)
	part, _ = form.CreateFormFile("video", "containership.mp4")
	part.Write(videoData)
	form.Close()
	req := httptest.NewRequest("POST", "/api/containerships", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatal("create draft", w.Code, w.Body.String())
	}
	ship := decode(w)
	if ship["capacity"] != float64(0) || ship["draft"] != float64(0) {
		t.Fatal("API draft parameters lost", ship)
	}

	id := int64(ship["id"].(float64))
	var emptyBusinessFields bool
	if err := db.Raw("SELECT short_description IS NULL AND capacity IS NULL AND draft IS NULL FROM containerships WHERE id = ?", id).Scan(&emptyBusinessFields).Error; err != nil || !emptyBusinessFields {
		t.Fatal("draft business fields must be SQL NULL", err)
	}
	if int64(ship["creator_id"].(float64)) != userID {
		t.Fatal("creator spoofed")
	}
	if w = call("GET", "/api/containerships/draft", token, nil); w.Code != 200 {
		t.Fatal("draft", w.Code)
	}
	if data := decode(w); data["capacity"] != float64(0) || data["draft"] != float64(0) {
		t.Fatal("stored API draft parameters lost", w.Body.String())
	}
	otherLogin := login + "_other"
	w = call("POST", "/api/users/register", "", map[string]string{"login": otherLogin, "password": password, "name": "Другой создатель"})
	if w.Code != 201 {
		t.Fatal("other user")
	}
	w = call("POST", "/api/users/auth", "", map[string]string{"login": otherLogin, "password": password})
	other := decode(w)["access_token"].(string)
	if w = call("PUT", "/api/containerships/publish", other, publication); w.Code != 404 {
		t.Fatal("other user published someone else's draft", w.Code)
	}
	if w = call("PUT", "/api/containerships/publish", token, map[string]any{"short_description": "", "capacity": 0, "draft": 0}); w.Code != 400 {
		t.Fatal("invalid publish", w.Code)
	}
	if w = call("PUT", "/api/containerships/publish", token, publication); w.Code != 200 {
		t.Fatal("publish", w.Code, w.Body.String())
	}
	published := decode(w)
	attributes, ok := published["attributes"].([]any)
	if !ok {
		t.Fatal("missing embedded attributes", w.Body.String())
	}
	found := map[string]string{}
	for _, raw := range attributes {
		attribute := raw.(map[string]any)
		found[attribute["name"].(string)] = attribute["value"].(string)
	}
	if found["Тип контейнеровоза"] != "Post-Panamax" || found["Вместимость"] != "22000" || found["Осадка"] != "14.5" {
		t.Fatal("publication attributes mismatch", found)
	}
	if w = call("DELETE", fmt.Sprintf("/api/containerships/%d", id), other, nil); w.Code != 404 {
		t.Fatal("other user deleted card", w.Code)
	}
	if w = call("POST", fmt.Sprintf("/api/containerships/%d/like", id), token, map[string]int{"liked": 1}); w.Code != 200 {
		t.Fatal("like", w.Code)
	}

	// Repeating the same intent must not create duplicate likes.
	if w = call("POST", fmt.Sprintf("/api/containerships/%d/like", id), token, map[string]int{"liked": 1}); w.Code != 200 || decode(w)["like_count"] != float64(1) {
		t.Fatal("duplicate like changed the count", w.Body.String())
	}
	w = call("GET", fmt.Sprintf("/containerships/feed/%d", id), token, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `aria-pressed="true"`) {
		t.Fatal("feed lost the user's like", w.Body.String())
	}
	if w = call("POST", fmt.Sprintf("/api/containerships/%d/like", id), token, map[string]int{"liked": 0}); w.Code != 200 || decode(w)["like_count"] != float64(0) {
		t.Fatal("unlike failed", w.Body.String())
	}
	w = call("GET", fmt.Sprintf("/containerships/feed/%d", id), token, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `aria-pressed="false"`) {
		t.Fatal("feed did not clear the like")
	}
	w = call("GET", fmt.Sprintf("/containerships/feed/%d", id), "", nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), `class="containerships-icon containerships-like"`) || !strings.Contains(w.Body.String(), "Войти, чтобы поставить лайк") {
		t.Fatal("guest like must lead to sign-in")
	}
	if w = call("POST", "/api/users/logout", token, nil); w.Code != 200 {
		t.Fatal("logout", w.Code)
	}
	if w = call("GET", "/api/containerships/draft", token, nil); w.Code != 401 {
		t.Fatal("revoked token still accepted", w.Code)
	}
	if w = call("GET", "/api/containerships", token, nil); w.Code != 200 {
		t.Fatal("revoked token blocked public read", w.Code)
	}
	t.Log("registration, password verification, guest 401, creator isolation, auto creator_id, publish, like and Redis blacklist: PASS")
}
