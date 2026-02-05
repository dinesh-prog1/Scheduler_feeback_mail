package controller

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"

	"schedulaer_employee/models"
)

// GetFeedbackForm shows the multi-service feedback form
// GET /feedback/{id}
func (h *Handler) GetFeedbackForm(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid feedback ID"})
		return
	}

	feedback, err := h.service.GetFeedbackByID(r.Context(), id)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "Feedback request not found"})
		return
	}

	pending, err := h.service.GetPendingFeedbacksByCompany(
		r.Context(), feedback.CompanyID,
	)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unable to load feedback services"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(pending)
}

// SubmitMultiServiceFeedback handles the feedback submission
// POST /feedback/{id}/multi-response
func (h *Handler) SubmitMultiServiceFeedback(w http.ResponseWriter, r *http.Request) {
	// Rate limiting check
	clientIP := getClientIP(r)
	if !h.checkRateLimit(clientIP) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		json.NewEncoder(w).Encode(map[string]string{"error": "Too many requests. Please try again later."})
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid feedback ID"})
		return
	}

	var req models.MultiServiceFeedback
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request body"})
		return
	}

	// Validate ratings: if provided (!=0), must be between 1 and 5
	if (req.WhatsAppRating != 0 && (req.WhatsAppRating < 1 || req.WhatsAppRating > 5)) ||
		(req.PunchRating != 0 && (req.PunchRating < 1 || req.PunchRating > 5)) ||
		(req.FeedRating != 0 && (req.FeedRating < 1 || req.FeedRating > 5)) ||
		(req.PayrollRating != 0 && (req.PayrollRating < 1 || req.PayrollRating > 5)) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "ratings must be between 1 and 5"})
		return
	}

	// Ensure at least one rating is provided
	if req.WhatsAppRating == 0 && req.PunchRating == 0 && req.FeedRating == 0 && req.PayrollRating == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "at least one rating must be provided"})
		return
	}

	// Validate comment lengths (max 1000 chars)
	if len(req.WhatsAppComment) > 1000 || len(req.PunchComment) > 1000 ||
		len(req.FeedComment) > 1000 || len(req.PayrollComment) > 1000 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "comments must be less than 1000 characters"})
		return
	}

	if err := h.service.SubmitMultiServiceFeedback(r.Context(), id, req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
}

// GetFeedbackItems returns items for a feedback request
// GET /feedback/{id}/items
func (h *Handler) GetFeedbackItems(w http.ResponseWriter, r *http.Request) {
	fid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || fid <= 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid feedback id"})
		return
	}

	items, err := h.service.GetFeedbackItems(r.Context(), fid)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to load services"})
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

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(out)
}

// getClientIP extracts client IP from request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxied requests)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	// Fall back to RemoteAddr
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return ip
	}
	return r.RemoteAddr
}
