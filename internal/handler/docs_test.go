package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestRegisterAPIDocs(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("development exposes ui and generated spec", func(t *testing.T) {
		r := gin.New()
		registerAPIDocs(r.Group("/api/v1"), "development")

		for _, path := range []string{"/api/v1/docs/index.html", "/api/v1/docs/doc.json"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)
			r.ServeHTTP(w, req)
			assert.Equal(t, http.StatusOK, w.Code, path)
		}
	})

	for _, env := range []string{"production", "prod", "staging", "test", ""} {
		t.Run("hidden for "+env, func(t *testing.T) {
			r := gin.New()
			registerAPIDocs(r.Group("/api/v1"), env)
			registerNoRoute(r, Deps{})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/docs/index.html", nil)
			r.ServeHTTP(w, req)
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.Contains(t, w.Body.String(), "NOT_FOUND")
			assert.NotContains(t, w.Body.String(), "<html")
		})
	}
}
