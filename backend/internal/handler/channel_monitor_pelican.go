package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pelican"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
)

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
	model := c.DefaultQuery("model", pelican.Model)
	if !pelican.SupportsModel(model) {
		response.BadRequest(c, "unsupported pelican model")
		return
	}
	result, err := h.service.PelicanHistory(c.Request.Context(), id, filter, model)
	if err != nil {
		response.NotFound(c, "pelican history unavailable")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, result)
}
