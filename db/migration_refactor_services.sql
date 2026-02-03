-- Refactor feedback_requests to store multiple service ratings and comments in a single row
-- This follows industrial standards for structured feedback within a single survey/request

ALTER TABLE feedback_requests 
  ADD COLUMN IF NOT EXISTS whatsapp_rating INTEGER,
  ADD COLUMN IF NOT EXISTS whatsapp_comment TEXT,
  ADD COLUMN IF NOT EXISTS punch_rating INTEGER,
  ADD COLUMN IF NOT EXISTS punch_comment TEXT,
  ADD COLUMN IF NOT EXISTS feed_rating INTEGER,
  ADD COLUMN IF NOT EXISTS feed_comment TEXT,
  ADD COLUMN IF NOT EXISTS payroll_rating INTEGER,
  ADD COLUMN IF NOT EXISTS payroll_comment TEXT;

-- We can keep the existing rating and response_text columns for 'General' summary or legacy support
-- but the new structure will prioritize the columns above.
