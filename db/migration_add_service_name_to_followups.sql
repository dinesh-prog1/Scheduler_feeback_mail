-- Add service_name to followup_schedules so followups can be created per-service
ALTER TABLE followup_schedules ADD COLUMN IF NOT EXISTS service_name text DEFAULT 'General';
