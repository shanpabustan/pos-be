// Command platform-admin bootstraps platform console access on a server,
// where no admin exists yet to use POST /api/v1/platform/admins.
//
//	ENVIRONMENT=production go run ./cmd/platform-admin -email ops@example.com -name "Ops" [-role super_admin]
//
// The user is created when the email is new. The password comes from
// PLATFORM_ADMIN_PASSWORD, or a random one is generated and printed once.
// It loads configuration like the template's main.go (.env + envs/.env-<ENVIRONMENT>)
// and connects as app_platform.
package main

import (
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"

	appconfig "golang-template-v3.2/internal/config"
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/shared/security"
	"golang-template-v3.2/pkg/config"

	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func main() {
	email := flag.String("email", "", "admin email (required)")
	name := flag.String("name", "", "display name for a new user")
	role := flag.String("role", "super_admin", "super_admin | support | billing")
	flag.Parse()
	if *email == "" {
		flag.Usage()
		os.Exit(2)
	}
	switch *role {
	case "super_admin", "support", "billing":
	default:
		log.Fatalf("unknown role %q", *role)
	}

	_ = godotenv.Load(".env")
	env := strings.ToLower(os.Getenv("ENVIRONMENT"))
	if err := godotenv.Load(fmt.Sprintf("./envs/.env-%s", env)); err != nil {
		log.Printf("no env file for %q (%v); using the process environment", env, err)
	}
	if !config.PostgreSQLConnect() {
		log.Fatal("database connection failed")
	}
	cfg, err := appconfig.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.FromTemplate(cfg, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		log.Fatal(err)
	}

	password, generated := os.Getenv("PLATFORM_ADMIN_PASSWORD"), false
	err = db.Platform.Transaction(func(tx *gorm.DB) error {
		var ids []database.IDRow
		if err := tx.Raw(`SELECT id FROM iam.users WHERE email = ?::citext`, *email).Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			if password == "" {
				password, generated = security.TemporaryPassword(), true
			}
			hash, err := security.HashPassword(password)
			if err != nil {
				return err
			}
			display := *name
			if display == "" {
				display = *email
			}
			if err := tx.Raw(`INSERT INTO iam.users (email, display_name, password_hash) VALUES (?::citext, ?, ?) RETURNING id`,
				*email, display, hash).Scan(&ids).Error; err != nil {
				return err
			}
		} else if password != "" {
			hash, err := security.HashPassword(password)
			if err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE iam.users SET password_hash = ? WHERE id = ?`, hash, ids[0].ID).Error; err != nil {
				return err
			}
		}
		return tx.Exec(`INSERT INTO platform.platform_admins (user_id, role) VALUES (?, ?)
		                ON CONFLICT (user_id) DO UPDATE SET role = EXCLUDED.role, status = 'active'`, ids[0].ID, *role).Error
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s is now a platform %s\n", *email, *role)
	if generated {
		fmt.Printf("temporary password (shown once): %s\n", password)
	}
}
