package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/wire"
)

func SetUpTicketRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	c := app.Controllers.GeneralControllers.TicketController
	tickets := v1.Group("/tickets")
	tickets.GET("/categories", c.Categories)
	tickets.GET("/options/:category", c.Options)
	tickets.POST("", c.Create)
	tickets.GET("", c.List)
	tickets.GET("/:id", c.Thread)
	tickets.POST("/:id/messages", c.AddMessage)
	tickets.GET("/:id/messages/:messageId/attachments/:attachmentId", c.Attachment)

	admin := v1.Group("/admin/tickets")
	admin.GET("", c.AdminList)
	admin.PUT("/:id/status", c.SetStatus)
}
