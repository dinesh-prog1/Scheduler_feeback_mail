-- Insert a non-admin viewer user for testing role-based access control
INSERT INTO admins (email, password_hash, role, is_active)
VALUES (
    'viewer@example.com',
    '$2a$10$6/287M0Tn2AUD9s.zBaCYeas13lxoVSrAQQriiLRX/gmc7gyFWZ12',
    'viewer',
    true
);
