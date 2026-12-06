package main

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // SQLite driver written in pure Go (no C compiler needed)
)

// The whole database is one file: backend/data/school.db
// The tables are in database/schema.sql and the demo data in database/seed.sql.
// Both files are run automatically the first time the server starts.

func openDatabase(path, sqlDir string) *sql.DB {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	conn, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		log.Fatal(err)
	}
	conn.SetMaxOpenConns(4)

	runSQLFile(conn, filepath.Join(sqlDir, "schema.sql"))
	upgradeDatabase(conn)

	var count int
	conn.QueryRow("SELECT COUNT(*) FROM students").Scan(&count)
	if count == 0 {
		log.Println("Empty database: loading demo students, marks, teachers and notices")
		runSQLFile(conn, filepath.Join(sqlDir, "seed.sql"))
	}
	return conn
}

// runSQLFile runs every statement in a .sql file inside one transaction.
func runSQLFile(conn *sql.DB, file string) {
	text, err := os.ReadFile(file)
	if err != nil {
		log.Fatal("cannot read ", file, ": ", err)
	}
	tx, err := conn.Begin()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := tx.Exec(string(text)); err != nil {
		tx.Rollback()
		log.Fatal("error in ", file, ": ", err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}
}

// upgradeDatabase adds columns that are new since the database file was first made,
// so an old school.db keeps working without deleting it.
func upgradeDatabase(conn *sql.DB) {
	var found int
	conn.QueryRow("SELECT COUNT(*) FROM pragma_table_info('students') WHERE name = 'password'").Scan(&found)
	if found == 0 {
		log.Println("Adding the student password column")
		if _, err := conn.Exec("ALTER TABLE students ADD COLUMN password TEXT NOT NULL DEFAULT ''"); err != nil {
			log.Fatal(err)
		}
	}
}
