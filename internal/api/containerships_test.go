package api

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestContainershipsPreview(t *testing.T) {
	old, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	server := NewPreviewServer()
	tests := []struct {
		path   string
		status int
		cards  int
	}{
		{"/containerships", 200, 7},
		{"/containerships?minCapacity=12000&maxCapacity=15000", 200, 4},
		{"/containerships?minCapacity=20000&maxCapacity=30000", 200, 0},
		{"/containerships?minCapacity=bad", 400, -1},
		{"/containerships/feed/1", 200, -1},
		{"/containerships/feed/1?next=true", 200, -1},
		{"/containerships/feed/9", 404, -1},
		{"/containerships/feed/8", 404, -1},
		{"/containerships/add", 200, -1},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			server.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
			if w.Code != tt.status {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
			body := w.Body.String()
			if tt.cards >= 0 && strings.Count(body, `class="containerships-card"`) != tt.cards {
				t.Fatalf("incorrect number of published cards")
			}
			if strings.Contains(body, "<script") || strings.Contains(body, "onerror=") {
				t.Fatal("Preview uses JavaScript")
			}
			if tt.path == "/containerships/feed/1?next=true" && !strings.Contains(body, "One Spirit") {
				t.Fatal("next does not select next ship")
			}
		})
	}

	for _, tt := range []struct {
		path, name string
		arrow      bool
	}{
		{"/containerships/feed/7", "Ocean Pioneer", true},
		{"/containerships/feed/7?next=true", "MSC Aurora", true},
		{"/containerships/feed/7?next=true&minCapacity=14000&maxCapacity=16000", "One Spirit", true},
		{"/containerships/feed/4?next=true&minCapacity=8000&maxCapacity=8000", "Atlantic Carrier", true},
		{"/containerships/feed/7?next=true&minCapacity=99000&maxCapacity=100000", "В ленте пока нет", false},
	} {
		w := httptest.NewRecorder()
		server.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), tt.name) {
			t.Fatalf("carousel %s: %d %s", tt.path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), `aria-label="Следующий контейнеровоз"`) != tt.arrow {
			t.Fatalf("carousel arrow missing: %s", tt.path)
		}
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequest("POST", "/containerships/draft", strings.NewReader("name=test")))
	if w.Code != 404 {
		t.Fatal("Preview must not accept draft creation")
	}
}
