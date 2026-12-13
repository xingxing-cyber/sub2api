package handler

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/profit"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

type ProfitHandler struct{ store profit.Store }

func NewProfitHandler(db *sql.DB) *ProfitHandler { return &ProfitHandler{profit.Store{DB: db}} }
func (h *ProfitHandler) RequireAdmin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	if !ok || subject.UserID <= 0 || role != "admin" || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Full administrator access required")
		c.Abort()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}
func profitResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		response.Success(c, data)
	case errors.Is(err, profit.ErrInvalid):
		response.BadRequest(c, "Invalid profit parameters")
	case errors.Is(err, profit.ErrConflict):
		response.Error(c, 409, "Account or price changed; refresh and retry")
	default:
		slog.Error("profit analysis failed", "path", c.FullPath(), "error", err)
		response.Error(c, 500, "Profit analysis failed")
	}
}
func (h *ProfitHandler) Report(c *gin.Context) {
	d, err := profit.Dates(c.Query("from"), c.Query("to"))
	if err != nil {
		profitResponse(c, nil, err)
		return
	}
	data, err := h.store.Report(c.Request.Context(), d)
	profitResponse(c, data, err)
}
func (h *ProfitHandler) Losses(c *gin.Context) {
	d, err := profit.Dates(c.Query("from"), c.Query("to"))
	g, e1 := strconv.ParseInt(c.DefaultQuery("group", "-1"), 10, 64)
	a, e2 := strconv.ParseInt(c.DefaultQuery("account", "0"), 10, 64)
	b, e3 := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || e1 != nil || e2 != nil || e3 != nil || g < -1 || a < 0 || b < 0 {
		profitResponse(c, nil, profit.ErrInvalid)
		return
	}
	data, err := h.store.Losses(c.Request.Context(), d, g, a, b)
	profitResponse(c, data, err)
}
func (h *ProfitHandler) Accounts(c *gin.Context) {
	data, err := h.store.Accounts(c.Request.Context())
	profitResponse(c, data, err)
}
func (h *ProfitHandler) History(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		profitResponse(c, nil, profit.ErrInvalid)
		return
	}
	data, err := h.store.History(c.Request.Context(), id)
	profitResponse(c, data, err)
}
func (h *ProfitHandler) SaveRates(c *gin.Context) {
	var in profit.Change
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if err := c.ShouldBindJSON(&in); err != nil {
		profitResponse(c, nil, profit.ErrInvalid)
		return
	}
	actor, _ := middleware.GetAuthSubjectFromContext(c)
	err := h.store.Save(c.Request.Context(), in, actor.UserID)
	profitResponse(c, gin.H{"updated": len(in.Targets)}, err)
}
