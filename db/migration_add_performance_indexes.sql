-- Migration: Add performance indexes
-- Purpose: Improve query performance on large datasets
-- Created: 2026-02-03

-- Index for company_id lookups (GetPendingByCompany)
CREATE INDEX IF NOT EXISTS idx_feedback_requests_company_id 
    ON feedback_requests(company_id);

-- Index for response_received lookups (GetResponses)
CREATE INDEX IF NOT EXISTS idx_feedback_requests_response 
    ON feedback_requests(response_received);

-- Composite index for company + response status
CREATE INDEX IF NOT EXISTS idx_feedback_requests_company_response 
    ON feedback_requests(company_id, response_received);

-- Index for scheduler to find due schedules
CREATE INDEX IF NOT EXISTS idx_followup_schedules_active 
    ON followup_schedules(active);

-- Index for next_send_at lookups in scheduler
CREATE INDEX IF NOT EXISTS idx_followup_schedules_next_send 
    ON followup_schedules(next_send_at);

-- Composite index for active + next send time
CREATE INDEX IF NOT EXISTS idx_followup_schedules_active_next_send 
    ON followup_schedules(active, next_send_at);
