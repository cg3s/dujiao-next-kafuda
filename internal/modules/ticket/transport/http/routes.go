package tickethttp

import "github.com/gin-gonic/gin"

func RegisterAdminRoutes(r gin.IRoutes, h *Handler) {
	r.GET("/settings/tickets", noStore, h.settings)
	r.PUT("/settings/tickets", noStore, h.settings)
	r.GET("/ticket-statistics", noStore, h.statistics)
	r.GET("/tickets/:id/attachments/:attachment_id", noStore, h.Attachment("staff"))
	r.GET("/tickets", noStore, h.handle("staff", "list"))
	r.GET("/tickets/:id", noStore, h.handle("staff", "detail"))
	r.GET("/tickets/:id/messages", noStore, h.handle("staff", "history"))
	for _, op := range []string{"claim", "assign", "priority", "notes", "messages", "close", "read", "retry"} {
		r.POST("/tickets/:id/"+op, noStore, h.handle("staff", op))
	}
}

func RegisterUserRoutes(read, write gin.IRoutes, h *Handler) {
	read.GET("/orders/:order_no/tickets", noStore, h.handle("user", "list"))
	write.POST("/orders/:order_no/tickets", noStore, h.handle("user", "create"))
	read.GET("/tickets", noStore, h.handle("user", "list"))
	read.GET("/ticket-sources", noStore, h.handle("user", "sources"))
	write.POST("/tickets", noStore, h.handle("user", "create"))
	registerConversation(read, write, h, "user", "/tickets/:ticket_no")
}

func RegisterGuestRoutes(read, write gin.IRoutes, h *Handler) {
	const path = "/orders/:order_no/tickets"
	read.GET(path, noStore, h.handle("guest", "list"))
	write.POST(path, noStore, h.handle("guest", "create"))
	registerConversation(read, write, h, "guest", path+"/:ticket_no")
}

func registerConversation(read, write gin.IRoutes, h *Handler, kind, path string) {
	read.GET(path+"/attachments/:attachment_id", noStore, h.Attachment(kind))
	read.GET(path, noStore, h.handle(kind, "detail"))
	read.GET(path+"/messages", noStore, h.handle(kind, "history"))
	for _, op := range []string{"messages", "read", "close"} {
		write.POST(path+"/"+op, noStore, h.handle(kind, op))
	}
}
