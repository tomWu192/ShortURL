package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCreateAndRedirectAfterRestart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	path := filepath.Join(t.TempDir(), "links.db")
	store, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	router := newRouter(store, "https://s.example")
	const destination = "https://example.org/a%2Fb?q=one%20two#section"

	request := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"url":"`+destination+`"}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	var link struct{ Code, ShortURL string }
	if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &link) != nil {
		t.Fatalf("create returned %d %q", response.Code, response.Body.String())
	}
	if len(link.Code) != codeLength || link.ShortURL != "https://s.example/"+link.Code {
		t.Fatalf("unexpected short link: %+v", link)
	}

	assertRedirect := func(handler http.Handler, method string) {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/"+link.Code, nil))
		if response.Code != http.StatusFound || response.Header().Get("Location") != destination || response.Body.Len() != 0 {
			t.Fatalf("unexpected redirect: %d %v %q", response.Code, response.Header(), response.Body.String())
		}
	}

	assertRedirect(router, http.MethodGet)
	if err := store.db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	router = newRouter(reopened, "https://s.example")
	assertRedirect(router, http.MethodGet)
	assertRedirect(router, http.MethodHead)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/unknown1", nil))
	if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected missing link response: %d %v", response.Code, response.Header())
	}
}

func TestRejectInvalidRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := openStore(filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	router := newRouter(store, "https://s.example")

	cases := []struct {
		name string
		body string
		want int
	}{
		{"missing scheme", `{"url":"example.org"}`, 400},
		{"script scheme", `{"url":"javascript:alert(1)"}`, 400},
		{"credentials", `{"url":"https://one:two@example.org"}`, 400},
		{"out of range port", `{"url":"https://example.org:99999"}`, 400},
		{"trailing JSON", `{"url":"https://example.org"} {}`, 400},
		{"body too large", `{"url":"` + strings.Repeat("a", 33<<10) + `"}`, 413},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(tc.body)))
			if response.Code != tc.want {
				t.Fatalf("got %d, want %d", response.Code, tc.want)
			}
		})
	}
}

func BenchmarkRedirect(b *testing.B) {
	gin.SetMode(gin.TestMode)
	store, err := openStore(filepath.Join(b.TempDir(), "links.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.db.Close()
	code, err := store.create(context.Background(), "https://example.org/a")
	if err != nil {
		b.Fatal(err)
	}
	router := newRouter(store, "https://s.example")
	request := httptest.NewRequest(http.MethodGet, "/"+code, nil)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusFound {
			b.Fatal(response.Code)
		}
	}
}
