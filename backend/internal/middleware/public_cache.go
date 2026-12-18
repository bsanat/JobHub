package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// PublicCache lets the CDN keep successful answers of public, session-free
// GET endpoints (vacancy and company lists) for a short time, so most
// visitors get them from the edge instead of the database. Errors and other
// methods stay no-store.
func PublicCache(value string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			c.Writer = &cacheOnOK{ResponseWriter: c.Writer, value: value}
		}
		c.Next()
	}
}

type cacheOnOK struct {
	gin.ResponseWriter
	value string
	done  bool
}

func (w *cacheOnOK) WriteHeader(code int) {
	if !w.done {
		w.done = true
		if code == http.StatusOK {
			w.Header().Set("Cache-Control", w.value)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *cacheOnOK) Write(b []byte) (int, error) {
	if !w.done {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *cacheOnOK) WriteString(s string) (int, error) {
	if !w.done {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.WriteString(s)
}
