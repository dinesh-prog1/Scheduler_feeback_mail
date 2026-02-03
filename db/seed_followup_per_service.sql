-- Seed followup_schedules per company per service (example)
INSERT INTO followup_schedules (company_id, frequency, interval_value, last_sent_at, next_send_at, active, created_at, service_name)
SELECT c.id, 'WEEKLY', 1, NULL, NOW() + INTERVAL '1 day', true, NOW(), v.service
FROM onboarded_companies c
CROSS JOIN (VALUES ('WhatsApp'),('CompanyFeed'),('Punch'),('Payroll')) AS v(service)
WHERE NOT EXISTS (
  SELECT 1 FROM followup_schedules fs WHERE fs.company_id = c.id AND fs.service_name = v.service
);
