package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDailyWheelAuthorizationBeforeDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name                            string
		signedIn, admin, scoped, simple bool
		want                            int
	}{
		{name: "anonymous", want: 401},
		{name: "user cannot configure", signedIn: true, want: 403},
		{name: "scoped admin cannot configure", signedIn: true, admin: true, scoped: true, want: 403},
		{name: "simple mode", signedIn: true, admin: true, simple: true, want: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewDailyWheelHandler(nil, nil, nil, &config.Config{})
			if tc.simple {
				h.cfg.RunMode = config.RunModeSimple
			}
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if tc.signedIn {
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
				}
				role := "user"
				if tc.admin {
					role = "admin"
				}
				c.Set(string(middleware.ContextKeyUserRole), role)
				if tc.scoped {
					c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
				}
				c.Next()
			})
			r.GET("/config", h.AdminConfig)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/config", nil))
			require.Equal(t, tc.want, w.Code)
		})
	}
}
func TestDailyWheelSpinRequiresVersionAndDate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDailyWheelHandler(nil, nil, nil, &config.Config{})
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7}) })
	r.POST("/spin", h.Spin)
	for _, body := range []string{`{}`, `{"config_version":1}`, `{"activity_date":"2026-12-01"}`, `{"config_version":0,"activity_date":"2026-12-01"}`, strings.Repeat("x", 5000)} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/spin", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		require.Equal(t, 400, w.Code)
	}
}
