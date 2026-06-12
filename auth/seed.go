package auth

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	"golang.org/x/crypto/bcrypt"
)

type Seeder struct {
	db  *sql.DB
	cfg Config
}

func NewSeeder(db *sql.DB, cfg Config) *Seeder {
	return &Seeder{db: db, cfg: cfg}
}

func (s *Seeder) Seed() error {
	ctx := context.Background()

	_, err := s.db.ExecContext(ctx, `SELECT 1 FROM users LIMIT 1`)
	if err == nil {
		var count int
		s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
		if count > 0 {
			log.Printf("database already has %d users, skipping seed", count)
			return nil
		}
	}

	log.Println("seeding initial data...")

	if err := s.seedGroups(ctx); err != nil {
		return fmt.Errorf("seed groups: %w", err)
	}

	if err := s.seedSuperAdmin(ctx); err != nil {
		return fmt.Errorf("seed super_admin: %w", err)
	}

	log.Println("seed completed successfully")
	return nil
}

func (s *Seeder) seedGroups(ctx context.Context) error {
	groups := []string{"Группа A", "Группа B", "Группа C", "Группа D"}
	for _, name := range groups {
		_, err := s.db.ExecContext(ctx, `INSERT INTO groups (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Seeder) seedSuperAdmin(ctx context.Context) error {
	hash, err := bcrypt.GenerateFromPassword([]byte("Admin123!@#"), s.cfg.BcryptCost)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO users (username, email, password_hash, role)
		VALUES ('superadmin', 'admin@student-platform.local', $1, 'super_admin')
		ON CONFLICT (username) DO NOTHING
	`, string(hash))
	return err
}
