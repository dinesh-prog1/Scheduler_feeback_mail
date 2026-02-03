-- Refactor: Move multi-service response columns from feedback_requests to feedback_responses
-- feedback_responses will now store the actual content of the feedback

ALTER TABLE feedback_responses
  ADD COLUMN IF NOT EXISTS whatsapp_rating INTEGER,
  ADD COLUMN IF NOT EXISTS whatsapp_comment TEXT,
  ADD COLUMN IF NOT EXISTS punch_rating INTEGER,
  ADD COLUMN IF NOT EXISTS punch_comment TEXT,
  ADD COLUMN IF NOT EXISTS feed_rating INTEGER,
  ADD COLUMN IF NOT EXISTS feed_comment TEXT,
  ADD COLUMN IF NOT EXISTS payroll_rating INTEGER,
  ADD COLUMN IF NOT EXISTS payroll_comment TEXT;

-- Cleanup feedback_requests (optional but aligns with your requirement)
-- Note: We keep response_received and response_at in feedback_requests for tracking status
ALTER TABLE feedback_requests 
  DROP COLUMN IF EXISTS whatsapp_rating,
  DROP COLUMN IF EXISTS whatsapp_comment,
  DROP COLUMN IF EXISTS punch_rating,
  DROP COLUMN IF EXISTS punch_comment,
  DROP COLUMN IF EXISTS feed_rating,
  DROP COLUMN IF EXISTS feed_comment,
  DROP COLUMN IF EXISTS payroll_rating,
  DROP COLUMN IF EXISTS payroll_comment,
  DROP COLUMN IF EXISTS rating,
  DROP COLUMN IF EXISTS response_text;
