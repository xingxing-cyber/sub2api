package handler

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/dailywheel"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type DailyWheelHandler struct {
	wheel     *dailywheel.Service
	billing   *service.BillingCacheService
	authCache service.APIKeyAuthCacheInvalidator
	cfg       *config.Config
}

func NewDailyWheelHandler(db *sql.DB, billing *service.BillingCacheService, authCache service.APIKeyAuthCacheInvalidator, cfg *config.Config) *DailyWheelHandler {
	return &DailyWheelHandler{wheel: dailywheel.NewService(db), billing: billing, authCache: authCache, cfg: cfg}
}
func (h *DailyWheelHandler) subject(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Authentication required")
		return 0, false
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		response.Forbidden(c, "Daily rewards require standard mode")
		return 0, false
	}
	return subject.UserID, true
}

// Admin methods additionally require a full administrator identity; scoped
// management keys do not gain this financial capability by route discovery.
func (h *DailyWheelHandler) admin(c *gin.Context) (int64, bool) {
	id, ok := h.subject(c)
	if !ok {
		return 0, false
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != "admin" || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Full administrator access required")
		return 0, false
	}
	return id, true
}
func (h *DailyWheelHandler) Status(c *gin.Context) {
	id, ok := h.subject(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.wheel.Status(ctx, id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, data)
}
func (h *DailyWheelHandler) Spin(c *gin.Context) {
	id, ok := h.subject(c)
	if !ok {
		return
	}
	var input struct {
		Version int64  `json:"config_version" binding:"required,min=1"`
		Day     string `json:"activity_date" binding:"required"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "config_version is required")
		return
	}
	middleware.SetAuditAction(c, "daily_wheel.spin")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.wheel.Spin(ctx, id, input.Version, input.Day)
	if response.ErrorFrom(c, err) {
		return
	}
	// Commit precedes cache invalidation. A disconnected client can retry and
	// retrieve the same draw without a second credit; no detached goroutines.
	cacheCtx, cacheCancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
	defer cacheCancel()
	if h.billing != nil {
		if err := h.billing.InvalidateUserBalance(cacheCtx, id); err != nil {
			slog.Warn("daily wheel balance cache invalidation failed", "user_id", id, "error", err)
		}
	}
	if h.authCache != nil {
		h.authCache.InvalidateAuthCacheByUserID(cacheCtx, id)
	}
	response.Success(c, data)
}
func (h *DailyWheelHandler) History(c *gin.Context) {
	id, ok := h.subject(c)
	if !ok {
		return
	}
	h.history(c, id)
}
func (h *DailyWheelHandler) AdminHistory(c *gin.Context) {
	if _, ok := h.admin(c); !ok {
		return
	}
	h.history(c, 0)
}
func (h *DailyWheelHandler) history(c *gin.Context, userID int64) {
	page, size := response.ParsePagination(c)
	if page > 1000000 {
		response.BadRequest(c, "Page is too large")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.wheel.History(ctx, userID, page, size)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, size)
}
func (h *DailyWheelHandler) AdminConfig(c *gin.Context) {
	if _, ok := h.admin(c); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.wheel.Admin(ctx)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, data)
}
func (h *DailyWheelHandler) UpdateConfig(c *gin.Context) {
	id, ok := h.admin(c)
	if !ok {
		return
	}
	var input dailywheel.Config
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32768)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid wheel configuration")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.wheel.Update(ctx, id, input)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditAction(c, "daily_wheel.config.update")
	middleware.SetAuditExtra(c, map[string]any{"config_version": data.Version, "enabled": data.Enabled})
	response.Success(c, data)
}
