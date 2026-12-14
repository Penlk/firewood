package postgres

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	names, err := fs.Glob(files, "*.sql")
	if err != nil || len(names) == 0 {
		return fmt.Errorf("no SQL migrations found")
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(861052)"); err != nil {
			return err
		}
		const journal = `CREATE TABLE IF NOT EXISTS schema_migrations (
			filename text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now()
		)`
		if _, err := tx.Exec(ctx, journal); err != nil {
			return err
		}
		const appliedQuery = "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE filename = $1)"
		for _, name := range names {
			var applied bool
			if err := tx.QueryRow(ctx, appliedQuery, name).Scan(&applied); err != nil {
				return err
			}
			if applied {
				continue
			}
			sql, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("migration %s: %w", name, err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(filename) VALUES ($1)", name); err != nil {
				return err
			}
		}
		return nil
	})
}
