package migrate

import (
	"context"
	"embed"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func RunMigrations(db *pgxpool.Pool) error {
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	for _, f := range files {
		if f.IsDir() {
			continue
		}
		queryBytes, err := migrationFiles.ReadFile("migrations/" + f.Name())
		if err != nil {
			return fmt.Errorf("read file %s: %w", f.Name(), err)
		}
		query := string(queryBytes)

		_, err = db.Exec(context.Background(), query)
		if err != nil {
			return fmt.Errorf("exec migration %s: %w", f.Name(), err)
		}
		log.Printf("✅ Migration applied: %s", f.Name())
	}

	return nil
}
