//go:build unit

package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type pelicanRouteUserRepo struct {
	service.UserRepository
	user *service.User
}

func (r pelicanRouteUserRepo) GetByID(context.Context, int64) (*service.User, error) {
	return r.user, nil
}

func (r pelicanRouteUserRepo) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

func TestPelicanRegisteredRouteRequiresAdminJWT(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []string{"", "user", service.RoleAdmin} {
		t.Run("role="+role, func(t *testing.T) {
			user := &service.User{ID: 17, Email: "fixture@example.test", Role: role, Status: service.StatusActive}
			auth := service.NewAuthService(nil, nil, nil, nil, &config.Config{JWT: config.JWTConfig{Secret: "local-pelican-auth-fixture", ExpireHour: 1}}, nil, nil, nil, nil, nil, nil, nil, nil)
			users := service.NewUserService(pelicanRouteUserRepo{user: user}, nil, nil, nil)
			router := gin.New()
			admin := router.Group("/api/v1/admin", gin.HandlerFunc(middleware.NewAdminAuthMiddleware(auth, users, nil, nil)))
			registerChannelMonitorV2Routes(admin, &handler.Handlers{ChannelMonitorV2: handler.NewChannelMonitorV2Handler(nil, nil, nil)}, newChannelMonitorModeSettings(true, service.ChannelMonitorModeV2))
			// Invalid model lets an authorized request reach validation without
			// launching a paid probe or requiring an intelligence service.
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/channel-monitor-v2/pelican/1/run", strings.NewReader(`{"model":"invalid *"}`))
			req.Header.Set("Content-Type", "application/json")
			if role != "" {
				token, err := auth.GenerateToken(context.Background(), user)
				require.NoError(t, err)
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			want := http.StatusUnauthorized
			if role == "user" {
				want = http.StatusForbidden
			} else if role == service.RoleAdmin {
				want = http.StatusBadRequest
				require.Contains(t, w.Body.String(), "invalid pelican model")
			}
			require.Equal(t, want, w.Code, w.Body.String())
		})
	}
}
