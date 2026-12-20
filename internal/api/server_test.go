package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPagesAndFilter(t *testing.T) {
	t.Chdir("../..")
	router := NewPreviewServer()
	for _, path := range []string{"/containerships/feed", "/containerships", "/containerships/add", "/containerships?minCapacity=15000&maxCapacity=17000"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if strings.Contains(path, "minCapacity") && (!strings.Contains(w.Body.String(), "Emma Mærsk") || strings.Contains(w.Body.String(), "OOCL Hong Kong")) {
			t.Fatalf("unexpected filtered results")
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/containerships?minCapacity=17000&maxCapacity=15000", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid range: %d", w.Code)
	}
}
