package controller

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"schedulaer_employee/models"
)

// GET /admin/responses
func (h *Handler) ListResponses(w http.ResponseWriter, r *http.Request) {
	responses, err := h.service.GetResponses(r.Context())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(responses)
}

// GET /admin/feedback_responses?service=Name
func (h *Handler) ListFeedbackResponses(w http.ResponseWriter, r *http.Request) {
	service := r.URL.Query().Get("service")
	res, err := h.service.GetFeedbackResponses(r.Context(), service)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

// POST /admin/followups
func (h *Handler) CreateFollowup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CompanyID     int    `json:"company_id"`
		Frequency     string `json:"frequency"`
		IntervalValue int    `json:"interval_value"`
		NextSendAt    string `json:"next_send_at"` // Can be ISO 8601 or local time
		ServiceName   string `json:"service_name"` // optional: if empty, defaults to empty (will handle all services)
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request body"})
		return
	}

	log.Printf("[Controller] CREATE followup request: company_id=%d, frequency=%s, interval=%d, timezone=%s", in.CompanyID, in.Frequency, in.IntervalValue, h.timezone)

	// =======================
	// STRICT TIMEZONE PARSING
	// =======================

	if in.NextSendAt == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "next_send_at is required and must include timezone (RFC3339)",
		})
		return
	}

	t, err := time.Parse(time.RFC3339, in.NextSendAt)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "next_send_at must be RFC3339 with timezone (e.g. 2026-02-05T12:40:00+05:30)",
		})
		return
	}

	// 🔥 THIS IS THE KEY LINE
	next := t.UTC()

	// If service_name not provided, use empty string (indicates all services)
	serviceName := in.ServiceName
	if serviceName == "" {
		serviceName = "All" // marker for all services
	}

	f := &models.FollowupSchedule{
		CompanyID:     in.CompanyID,
		Frequency:     models.Frequency(in.Frequency),
		IntervalValue: in.IntervalValue,
		ServiceName:   serviceName,
		NextSendAt:    next,
		Active:        true,
		CreatedAt:     time.Now().UTC(),
	}

	log.Printf("[Controller] Creating followup schedule: company=%d, service=%s, scheduled_at=%s (UTC)", in.CompanyID, serviceName, next.Format(time.RFC3339))

	id, err := h.service.CreateFollowupSchedule(r.Context(), f)
	if err != nil {
		log.Printf("[Controller] ERROR: Failed to create followup: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	log.Printf("[Controller] Followup ID %d created successfully", id)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":               id,
		"scheduled_at_utc": next.Format(time.RFC3339),
		"message":          "Converted from timezone: " + h.timezone,
	})
}

// PATCH /admin/followups/{id}
func (h *Handler) PauseFollowup(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	err = h.service.PauseFollowup(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "follow-up paused",
	})
}
