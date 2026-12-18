package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPublicCacheOnlyOnSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	cache := PublicCache("public, s-maxage=60")
	r.GET("/ok", cache, func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"a": 1}) })
	r.GET("/missing", cache, func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{}) })
	for path, want := range map[string]string{"/ok": "public, s-maxage=60", "/missing": "no-store"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := w.Header().Get("Cache-Control"); got != want {
			t.Fatalf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}
