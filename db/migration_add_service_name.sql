-- Add service_name column to feedback_requests and feedback_responses
ALTER TABLE feedback_requests ADD COLUMN IF NOT EXISTS service_name text DEFAULT 'General';
ALTER TABLE feedback_responses ADD COLUMN IF NOT EXISTS service_name text DEFAULT 'General';

-- Backfill existing feedback_responses/service_name from feedback_requests where possible
UPDATE feedback_responses fr
SET service_name = qr.service_name
FROM feedback_requests qr
WHERE fr.feedback_request_id = qr.id AND fr.service_name IS NULL;
