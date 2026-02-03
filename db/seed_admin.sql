-- Seed an admin user into `admins` table.
-- Replace email and password_hash as needed. Password hash was generated with bcrypt.

INSERT INTO admins (email, password_hash, role, is_active)
VALUES (
    'admin@example.com',
    '$2a$10$Ul4tKrDRA60IPucyN6KgcuNp12uniPpcSK6rjbZog8nmiAcnE3j/K',
    'admin',
    true
);
