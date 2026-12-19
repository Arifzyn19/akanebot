package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx/v5" for database/sql

	"github.com/akane-bot/akane/migrations"
)

var schemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Migrate creates schema if needed and applies embedded migrations inside it.
// Application schema only: the whatsmeow store schema is owned by whatsmeow.
func Migrate(ctx context.Context, dsn, schema string) (uint, error) {
	if err := EnsureSchema(ctx, dsn, schema); err != nil {
		return 0, err
	}

	migrateDSN, err := WithSearchPath(dsn, schema)
	if err != nil {
		return 0, err
	}

	db, err := sql.Open("pgx/v5", migrateDSN)
	if err != nil {
		return 0, fmt.Errorf("open migration connection: %w", err)
	}
	defer db.Close()

	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return 0, fmt.Errorf("load embedded migrations: %w", err)
	}

	drv, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		return 0, fmt.Errorf("init migration driver: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", src, "pgx5", drv)
	if err != nil {
		return 0, fmt.Errorf("init migrator: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}

	v, _, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return 0, fmt.Errorf("read migration version: %w", err)
	}
	return v, nil
}

// EnsureSchema validates schema and creates it if missing.
func EnsureSchema(ctx context.Context, dsn, schema string) error {
	if !schemaRe.MatchString(schema) {
		return fmt.Errorf("invalid schema name %q", schema)
	}
	conn, err := pgxConnect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS "`+schema+`"`); err != nil {
		return fmt.Errorf("create schema %q: %w", schema, err)
	}
	return nil
}

// WithSearchPath returns dsn with search_path set to schema.
func WithSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
