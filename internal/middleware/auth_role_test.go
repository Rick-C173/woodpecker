package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"woodpecker/internal/model"
)

func TestAdminRoleGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		role       int16
		systemOK   bool
		platformOK bool
	}{
		{"普通用户", model.UserRoleUser, false, false},
		{"后台管理员", model.UserRoleSysAdmin, true, false},
		{"平台管理员", model.UserRoleTenantAdmin, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set(CtxAdminRole, tc.role); c.Next() })
			r.GET("/system", RequireSysAdmin(), func(c *gin.Context) { c.Status(http.StatusOK) })
			r.GET("/platform", RequireTenantAdmin(), func(c *gin.Context) { c.Status(http.StatusOK) })

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/system", nil))
			if tc.systemOK {
				assert.Equal(t, http.StatusOK, w.Code)
			} else {
				assert.Equal(t, http.StatusForbidden, w.Code)
			}

			w = httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/platform", nil))
			if tc.platformOK {
				assert.Equal(t, http.StatusOK, w.Code)
			} else {
				assert.Equal(t, http.StatusForbidden, w.Code)
			}
		})
	}
}
