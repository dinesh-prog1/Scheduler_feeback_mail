package controller

import (
	"net/http"
	"strconv"

	"schedulaer_employee/models"

	"github.com/gin-gonic/gin"
)

// GetFeedbackForm shows the multi-service feedback form
// GET /feedback/:id
func (h *Handler) GetFeedbackForm(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback ID"})
		return
	}

	feedback, err := h.service.GetFeedbackByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Feedback request not found"})
		return
	}

	pending, err := h.service.GetPendingFeedbacksByCompany(
		c.Request.Context(), feedback.CompanyID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to load feedback services"})
		return
	}

	c.JSON(http.StatusOK, pending)
}

// SubmitMultiServiceFeedback handles the feedback submission
// POST /feedback/:id/multi-response
func (h *Handler) SubmitMultiServiceFeedback(c *gin.Context) {
	// Rate limiting check
	clientIP := c.ClientIP()
	if !h.checkRateLimit(clientIP) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests. Please try again later."})
		return
	}

	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback ID"})
		return
	}

	var req models.MultiServiceFeedback
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Validate ratings: if provided (!=0), must be between 1 and 5
	if (req.WhatsAppRating != 0 && (req.WhatsAppRating < 1 || req.WhatsAppRating > 5)) ||
		(req.PunchRating != 0 && (req.PunchRating < 1 || req.PunchRating > 5)) ||
		(req.FeedRating != 0 && (req.FeedRating < 1 || req.FeedRating > 5)) ||
		(req.PayrollRating != 0 && (req.PayrollRating < 1 || req.PayrollRating > 5)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ratings must be between 1 and 5"})
		return
	}

	// Ensure at least one rating is provided
	if req.WhatsAppRating == 0 && req.PunchRating == 0 && req.FeedRating == 0 && req.PayrollRating == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one rating must be provided"})
		return
	}

	// Validate comment lengths (max 1000 chars)
	if len(req.WhatsAppComment) > 1000 || len(req.PunchComment) > 1000 ||
		len(req.FeedComment) > 1000 || len(req.PayrollComment) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "comments must be less than 1000 characters"})
		return
	}

	if err := h.service.SubmitMultiServiceFeedback(c.Request.Context(), id, req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Status(http.StatusOK)
}

// GetFeedbackItems returns items for a feedback request
// GET /feedback/:id/items
func (h *Handler) GetFeedbackItems(c *gin.Context) {
	fid, err := strconv.Atoi(c.Param("id"))
	if err != nil || fid <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback id"})
		return
	}

	items, err := h.service.GetFeedbackItems(c.Request.Context(), fid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load services"})
		return
	}

	type resp struct {
		ID      int    `json:"id"`
		Service string `json:"service"`
	}

	out := make([]resp, 0, len(items))
	for _, it := range items {
		out = append(out, resp{
			ID:      it.ID,
			Service: it.ServiceName,
		})
	}

	c.JSON(http.StatusOK, out)
}
