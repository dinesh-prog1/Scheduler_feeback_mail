package router

import (
	"schedulaer_employee/auth"
	"schedulaer_employee/controller"
	"schedulaer_employee/middleware"

	"github.com/gin-gonic/gin"
)

func New(h *controller.Handler, authService auth.TokenService) *gin.Engine {
	r := gin.Default()

	// Login endpoint
	r.POST("/login", h.Login)

	// Admin routes group
	admin := r.Group("/admin")
	admin.Use(middleware.JWTAuth(authService))
	{
		admin.GET("/responses", h.ListResponses)
		admin.POST("/followups", h.CreateFollowup)
		admin.PATCH("/followups/:id", h.PauseFollowup)
		admin.GET("/feedback_responses", h.ListFeedbackResponses)
	}

	// Feedback routes
	feedback := r.Group("/feedback")
	{
		feedback.GET("/:id", h.GetFeedbackForm)
		feedback.POST("/:id/multi-response", h.SubmitMultiServiceFeedback)
		feedback.GET("/:id/items", h.GetFeedbackItems)
	}

	return r
}
