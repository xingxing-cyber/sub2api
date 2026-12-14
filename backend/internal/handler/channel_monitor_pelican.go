package handler

import (
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/pelican"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

func (h *ChannelMonitorV2Handler) RunPelican(c *gin.Context) {
	if !channelMonitorV2IsAdmin(c) {
		response.Forbidden(c, "administrator required")
		return
	}
	id, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid group_id")
		return
	}
	var input struct {
		Model string `json:"model"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || !pelican.SupportsModel(input.Model) {
		response.BadRequest(c, "invalid pelican model")
		return
	}
	result, err := h.service.RunPelicanNow(c.Request.Context(), id, input.Model)
	if errors.Is(err, service.ErrPelicanBusy) {
		response.Error(c, http.StatusConflict, "pelican probe busy")
		return
	}
	if errors.Is(err, service.ErrPelicanCooldown) {
		c.Header("Retry-After", "10")
		response.Error(c, http.StatusTooManyRequests, "pelican probe cooldown")
		return
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Accepted(c, result)
}

func (h *ChannelMonitorV2Handler) PelicanHistory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid group_id")
		return
	}
	filter := service.ChannelMonitorV2Filter{}
	if !h.scopeFilter(c, &filter, channelMonitorV2IsAdmin(c)) {
		return
	}
	if filter.RestrictGroups {
		allowed := false
		for _, g := range filter.AllowedGroupIDs {
			if g == id {
				allowed = true
			}
		}
		if !allowed {
			response.NotFound(c, "group not found")
			return
		}
	}
	model := c.Query("model")
	if model != "" && !pelican.SupportsModel(model) {
		response.BadRequest(c, "unsupported pelican model")
		return
	}
	history := h.service.PelicanHistory
	if channelMonitorV2IsAdmin(c) {
		history = h.service.AdminPelicanHistory
	}
	result, err := history(c.Request.Context(), id, filter, model)
	if err != nil {
		response.NotFound(c, "pelican history unavailable")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, result)
}
