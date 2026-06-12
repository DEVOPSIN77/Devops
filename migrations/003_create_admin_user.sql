-- 003_create_admin_user.sql: Script to create initial admin user
-- Run this with: psql -f migrations/003_create_admin_user.sql

-- Generate bcrypt hash for password "Admin123!@#" using:
-- python3 -c "import bcrypt; print(bcrypt.hashpw(b'Admin123!@#', bcrypt.gensalt(12)).decode())"
-- OR use the Go seed functionality

-- Insert super admin if not exists
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM users WHERE username = 'superadmin') THEN
        INSERT INTO users (username, email, password_hash, role)
        VALUES (
            'superadmin',
            'admin@student-platform.local',
            '$2a$12$LJ3m4ys3Lk0TSwHnbfOMiOXPm1Qlq5GzGqYbJ8GqYbJ8GqYbJ8',
            'super_admin'
        );
        RAISE NOTICE 'Super admin user created';
    ELSE
        RAISE NOTICE 'Super admin user already exists';
    END IF;
END $$;
