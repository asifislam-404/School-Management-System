package main

import (
	"context"
	"database/sql"
	"fmt"
)

func seedManualAdmissionOptions(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for grade := 1; grade <= 10; grade++ {
		className := fmt.Sprintf("Class %d", grade)
		if _, err := tx.ExecContext(ctx, "INSERT INTO classes (name) VALUES (?) ON DUPLICATE KEY UPDATE id = id", className); err != nil {
			return err
		}
		var classID uint64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM classes WHERE name = ?", className).Scan(&classID); err != nil {
			return err
		}
		for _, section := range []string{"A", "B", "C"} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO sections (class_id, name) VALUES (?, ?)
 ON DUPLICATE KEY UPDATE name = ?`, classID, section, section); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
