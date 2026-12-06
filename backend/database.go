package main

import (
	"context"
	"database/sql"
	"errors"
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
	if err := addColumn(ctx, conn, "users", "registration_number", migrations.StudentRegistrationSchema); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, migrations.StudentAdmissionsSchema); err != nil {
		return fmt.Errorf("apply student admissions migration: %w", err)
	}
	if err := addColumn(ctx, conn, "users", "account_id", migrations.AccountIDsSchema); err != nil {
		return err
	}
	if err := addColumn(ctx, conn, "users", "teacher_status", migrations.TeacherDetailsSchema); err != nil {
		return err
	}
	if err := addColumn(ctx, conn, "users", "teacher_subject_id", migrations.TeacherSubjectSchema); err != nil {
		return err
	}
	if err := addColumn(ctx, conn, "student_admissions", "class_id", migrations.AdmissionManagementSchema); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `UPDATE student_admissions a JOIN sections s ON s.id = a.section_id
 SET a.class_id = s.class_id WHERE a.class_id IS NULL`); err != nil {
		return fmt.Errorf("backfill admission classes: %w", err)
	}
	for _, statement := range strings.Split(migrations.ClassAndTeacherSubjectsSchema, ";") {
		if statement = strings.TrimSpace(statement); statement != "" {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply curriculum migration: %w", err)
			}
		}
	}
	var groupType string
	if err := conn.QueryRowContext(ctx, `SELECT COLUMN_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE()
 AND TABLE_NAME = 'student_admissions' AND COLUMN_NAME = 'academic_group'`).Scan(&groupType); err != nil {
		return fmt.Errorf("read admission group schema: %w", err)
	}
	if groupType != "enum('Science','Arts','Commerce')" {
		for _, statement := range strings.Split(migrations.StandardizeAdmissionGroups, ";") {
			if statement = strings.TrimSpace(statement); statement != "" {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return fmt.Errorf("standardize admission groups: %w", err)
				}
			}
		}
	}
	if err := seedSchoolSubjects(ctx, conn); err != nil {
		return fmt.Errorf("seed school subjects: %w", err)
	}
	if err := seedManualAdmissionOptions(ctx, conn); err != nil {
		return fmt.Errorf("prepare manual admission classes and sections: %w", err)
	}
	return initializeAccountIDs(ctx, conn, cfg)
}

func addColumn(ctx context.Context, conn *sql.DB, table, column, migration string) error {
	var exists bool
	err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?)`, table, column).Scan(&exists)
	if err != nil {
		return fmt.Errorf("read %s.%s schema: %w", table, column, err)
	}
	if !exists {
		if _, err := conn.ExecContext(ctx, migration); err != nil {
			return fmt.Errorf("apply %s.%s migration: %w", table, column, err)
		}
	}
	return nil
}

func initializeAccountIDs(ctx context.Context, conn *sql.DB, cfg config.Config) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.SuperAdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash super admin password: %w", err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner uint64
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE role = ?
 ORDER BY COALESCE(account_id = ?, 0) DESC, COALESCE(email = NULLIF(?, ''), 0) DESC, id LIMIT 1 FOR UPDATE`,
		models.SuperAdmin, cfg.SuperAdminID, cfg.LegacySuperAdminEmail).Scan(&owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, "INSERT INTO users (full_name, account_id, password_hash, role) VALUES (?, ?, ?, ?)", "Super Admin", cfg.SuperAdminID, hash, models.SuperAdmin)
	case err == nil:
		_, err = tx.ExecContext(ctx, "UPDATE users SET account_id = ?, password_hash = ? WHERE id = ?", cfg.SuperAdminID, hash, owner)
	}
	if err != nil {
		return fmt.Errorf("provision super admin ID: %w", err)
	}
	if err := backfillAccountIDs(ctx, tx); err != nil {
		return fmt.Errorf("assign IDs to existing accounts: %w", err)
	}
	return tx.Commit()
}

func backfillAccountIDs(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, role FROM users WHERE
 (role = 'STUDENT' AND registration_number IS NULL) OR (role <> 'STUDENT' AND account_id IS NULL) ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type legacyAccount struct {
		id   uint64
		role string
	}
	var accounts []legacyAccount
	for rows.Next() {
		var a legacyAccount
		if err := rows.Scan(&a.id, &a.role); err != nil {
			return err
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	prefixes := map[string]string{
		models.SuperAdmin: "SUPER", models.Admin: "ADM", models.Teacher: "TCH", models.Guardian: "GDN", models.Student: "STU",
	}
	for _, a := range accounts {
		base := fmt.Sprintf("%s-%d", prefixes[a.role], a.id)
		update := "UPDATE users SET account_id = ? WHERE id = ? AND account_id IS NULL"
		if a.role == models.Student {
			update = "UPDATE users SET registration_number = ? WHERE id = ? AND registration_number IS NULL"
		}
		for candidate, suffix := base, 2; ; suffix++ {
			if _, err := tx.ExecContext(ctx, update, candidate, a.id); err != nil {
				var duplicate *mysql.MySQLError
				if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
					return err
				}
				candidate = fmt.Sprintf("%s-%d", base, suffix)
				continue
			}
			break
		}
	}
	return nil
}
