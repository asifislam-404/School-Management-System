package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"school/backend/migrations"
	"school/backend/models"
	"school/config"
)

func openDatabase(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	dsn, err := mysql.ParseDSN(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("invalid MYSQL_DSN")
	}
	dsn.ParseTime = true
	dsn.ClientFoundRows = true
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
	for _, statement := range strings.Split(migrations.AcademicSchema+"\n"+migrations.SchoolModulesSchema+"\n"+migrations.StudentPortalSchema+"\n"+migrations.SchoolOperationsSchema, ";") {
		if statement = strings.TrimSpace(statement); statement == "" {
			continue
		}
		if strings.HasPrefix(statement, "ALTER TABLE users MODIFY COLUMN role ") {
			var columnType string
			err := conn.QueryRowContext(ctx, "SELECT COLUMN_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='users' AND COLUMN_NAME='role'").Scan(&columnType)
			if err != nil {
				return fmt.Errorf("read user role schema: %w", err)
			}
			if strings.Contains(columnType, "'GUARDIAN'") {
				continue
			}
		}
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply school migrations: %w", err)
		}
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
