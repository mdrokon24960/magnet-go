package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer conn.Close(ctx)

	email := "admin@magnet.ai"
	password := "admin1234@"
	username := "admin"

	// 1. Hash password
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("failed to hash password: %v", err)
	}

	// 2. Insert user
	userID := uuid.New()
	_, err = conn.Exec(ctx, `
		INSERT INTO users (id, username, email, password_hash, status)
		VALUES ($1, $2, $3, $4, 'active')
		ON CONFLICT (email) DO UPDATE SET password_hash = $4;
	`, userID, username, email, string(hashed))
	if err != nil {
		log.Fatalf("failed to insert user: %v", err)
	}

	// Get the real ID if it was ON CONFLICT DO UPDATE
	var realUserID uuid.UUID
	err = conn.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&realUserID)
	if err != nil {
		log.Fatalf("failed to get user id: %v", err)
	}

	// 3. Assign roles (admin and super_admin)
	roles := []string{"admin", "super_admin"}
	for _, roleName := range roles {
		var roleID uuid.UUID
		err = conn.QueryRow(ctx, "SELECT id FROM roles WHERE name = $1", roleName).Scan(&roleID)
		if err != nil {
			log.Printf("role %s not found, skipping...", roleName)
			continue
		}

		_, err = conn.Exec(ctx, `
			INSERT INTO user_roles (user_id, role_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING;
		`, realUserID, roleID)
		if err != nil {
			log.Fatalf("failed to assign role %s: %v", roleName, err)
		}
	}

	fmt.Printf("✅ Seeded user %s with password %s\n", email, password)
	fmt.Println("Roles assigned: admin, super_admin")
}
