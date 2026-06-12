-- 002_seed.sql: Initial seed data

-- Create 4 groups for 120 students
INSERT INTO groups (name, max_students) VALUES
    ('Группа A', 30),
    ('Группа B', 30),
    ('Группа C', 30),
    ('Группа D', 30)
ON CONFLICT (name) DO NOTHING;

-- Create super_admin (password: Admin123!@#)
-- IMPORTANT: Change this password after first login!
INSERT INTO users (username, email, password_hash, role)
VALUES (
    'superadmin',
    'admin@student-platform.local',
    '$2a$12$LJ3m4ys3Lk0TSwHnbfOMiOXPm1Qlq5GzGqYbJ8GqYbJ8GqYbJ8', -- placeholder, replace with real bcrypt hash
    'super_admin'
)
ON CONFLICT (username) DO NOTHING;
