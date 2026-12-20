package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// Attribute data travels in existing responses, not a separate operation.
func TestContainershipsOpenAPIContract(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(containershipsOpenAPI, &spec); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		"/api/users/register":           "post",
		"/api/users/auth":               "post",
		"/api/users/logout":             "post",
		"/api/containerships":           "get post",
		"/api/containerships/draft":     "get",
		"/api/containerships/publish":   "put",
		"/api/containerships/feed":      "get",
		"/api/containerships/{id}":      "delete",
		"/api/containerships/{id}/like": "post",
		"/api/media/{name}":             "get",
	}
	for path, methods := range spec.Paths {
		allowed, ok := expected[path]
		if !ok {
			t.Errorf("unexpected path %s", path)
			continue
		}
		count := 0
		for _, method := range []string{"get", "post", "put", "delete", "patch"} {
			if _, exists := methods[method]; !exists {
				continue
			}
			count++
			found := false
			for _, want := range strings.Fields(allowed) {
				if method == want {
					found = true
				}
			}
			if !found {
				t.Errorf("unexpected %s %s", method, path)
			}
		}
		if count != len(strings.Fields(allowed)) {
			t.Errorf("incorrect methods for %s", path)
		}
		delete(expected, path)
	}
	for path := range expected {
		t.Errorf("missing path %s", path)
	}
}
