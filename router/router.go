package router

import (
	"net/http"

	"schedulaer_employee/auth"
	"schedulaer_employee/controller"
	"schedulaer_employee/middleware"
)

func New(h *controller.Handler, authService auth.TokenService) http.Handler {
	mux := http.NewServeMux()

	// Login endpoint
	mux.HandleFunc("POST /login", h.Login)

	// Admin routes with JWT auth middleware
	mux.HandleFunc("GET /admin/responses", middleware.JWTAuth(authService)(h.ListResponses))
	mux.HandleFunc("POST /admin/followups", middleware.JWTAuth(authService)(h.CreateFollowup))
	mux.HandleFunc("PATCH /admin/followups/{id}", middleware.JWTAuth(authService)(h.PauseFollowup))
	mux.HandleFunc("GET /admin/feedback_responses", middleware.JWTAuth(authService)(h.ListFeedbackResponses))

	// Feedback routes
	mux.HandleFunc("GET /feedback/{id}", h.GetFeedbackForm)
	mux.HandleFunc("POST /feedback/{id}/multi-response", h.SubmitMultiServiceFeedback)
	mux.HandleFunc("GET /feedback/{id}/items", h.GetFeedbackItems)

	return mux
}
