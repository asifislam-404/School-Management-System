package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"school/internal/config"
	"school/internal/models"
	"school/migrations"
)

func Open(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	dsn, err := mysql.ParseDSN(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("invalid MYSQL_DSN")
	}
	dsn.ParseTime = true
	conn, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}
	if err := initialize(ctx, conn, cfg); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func initialize(ctx context.Context, conn *sql.DB, cfg config.Config) error {
	if _, err := conn.ExecContext(ctx, migrations.InitialSchema); err != nil {
		return fmt.Errorf("apply initial migration: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.SuperAdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash super admin password: %w", err)
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO users (full_name, email, password_hash, role)
 VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE password_hash = ?, role = ?`,
		"Super Admin", cfg.SuperAdminEmail, hash, models.SuperAdmin, hash, models.SuperAdmin)
	if err != nil {
		return fmt.Errorf("upsert super admin: %w", err)
	}
	return nil
}
