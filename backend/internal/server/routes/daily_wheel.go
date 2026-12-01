package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerDailyWheelUserRoutes(authenticated *gin.RouterGroup, h *handler.Handlers) {
	if h.DailyWheel == nil {
		return
	}
	wheel := authenticated.Group("/rewards/daily-wheel")
	wheel.Use(dailyWheelNoStore)
	wheel.GET("", h.DailyWheel.Status)
	wheel.POST("/spin", h.DailyWheel.Spin)
	wheel.GET("/history", h.DailyWheel.History)
}
func registerDailyWheelAdminRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h.DailyWheel == nil {
		return
	}
	wheel := admin.Group("/rewards/daily-wheel")
	wheel.Use(dailyWheelNoStore)
	wheel.GET("", h.DailyWheel.AdminConfig)
	wheel.PUT("", h.DailyWheel.UpdateConfig)
	wheel.GET("/history", h.DailyWheel.AdminHistory)
}

func dailyWheelNoStore(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }
