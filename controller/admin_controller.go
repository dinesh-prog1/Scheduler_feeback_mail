package controller

import (
	"net/http"
	"strconv"
	"time"

	"schedulaer_employee/models"

	"github.com/gin-gonic/gin"
)

// GET /admin/responses
func (h *Handler) ListResponses(c *gin.Context) {
	responses, err := h.service.GetResponses(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, responses)
}

// GET /admin/feedback_responses?service=Name
func (h *Handler) ListFeedbackResponses(c *gin.Context) {
	service := c.Query("service")
	res, err := h.service.GetFeedbackResponses(c.Request.Context(), service)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// POST /admin/followups
func (h *Handler) CreateFollowup(c *gin.Context) {
	var in struct {
		CompanyID     int    `json:"company_id"`
		Frequency     string `json:"frequency"`
		IntervalValue int    `json:"interval_value"`
		NextSendAt    string `json:"next_send_at"`
		ServiceName   string `json:"service_name"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	next := time.Now().UTC()
	if in.NextSendAt != "" {
		if t, err := time.Parse(time.RFC3339, in.NextSendAt); err == nil {
			next = t
		}
	}
	f := &models.FollowupSchedule{
		CompanyID:     in.CompanyID,
		Frequency:     models.Frequency(in.Frequency),
		IntervalValue: in.IntervalValue,
		ServiceName:   in.ServiceName,
		NextSendAt:    next,
		Active:        true,
		CreatedAt:     time.Now().UTC(),
	}
	id, err := h.service.CreateFollowupSchedule(c.Request.Context(), f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// PATCH /admin/followups/:id
func (h *Handler) PauseFollowup(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	err = h.service.PauseFollowup(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "follow-up paused"})
}
