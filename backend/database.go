package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // SQLite driver written in pure Go (no C compiler needed)
)

// The whole database is one file: backend/data/school.db
// The tables are in database/schema.sql and the demo data in database/seed.sql.
// Both files are run automatically the first time the server starts.

var biometricDataDir = "data"

func openDatabase(path, sqlDir string) *sql.DB {
	biometricDataDir = filepath.Dir(path)
	if err := os.MkdirAll(biometricDataDir, 0o755); err != nil {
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
	seedAcademicDefaults(conn)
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

func hasColumn(conn *sql.DB, table, column string) bool {
	var found int
	conn.QueryRow("SELECT COUNT(*) FROM pragma_table_info('"+table+"') WHERE name = ?", column).Scan(&found)
	return found > 0
}

// upgradeDatabase adds columns and relaxes old check constraints so an existing school.db
// keeps working without deleting it.
func upgradeDatabase(conn *sql.DB) {
	if !hasColumn(conn, "students", "password") {
		log.Println("Adding the student password column")
		if _, err := conn.Exec("ALTER TABLE students ADD COLUMN password TEXT NOT NULL DEFAULT ''"); err != nil {
			log.Fatal(err)
		}
	}

	// Relax old CHECK constraints and migrate roll uniqueness to (academic_session_id, roll) and
	// (academic_session_id, class, section, class_roll) while preserving all existing student records.
	var tableSQL string
	conn.QueryRow("SELECT COALESCE(sql, '') FROM sqlite_master WHERE type = 'table' AND name = 'students'").Scan(&tableSQL)
	if strings.Contains(tableSQL, "section IN (1, 2)") || !hasColumn(conn, "students", "class_id") || !strings.Contains(tableSQL, "UNIQUE (academic_session_id, roll)") {
		log.Println("Upgrading students table for multi-session, multi-class and multi-section support")
		ctx := context.Background()
		sqlConn, err := conn.Conn(ctx)
		if err != nil {
			log.Fatal(err)
		}
		defer sqlConn.Close()

		if _, err := sqlConn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			log.Fatal(err)
		}
		tx, err := sqlConn.BeginTx(ctx, nil)
		if err != nil {
			log.Fatal(err)
		}
		insertCols := "id, roll, name, class, section, class_roll, gender, date_of_birth, religion, father_name, mother_name, blood_group, phone, address, password"
		if hasColumn(conn, "students", "class_id") {
			insertCols = "id, roll, name, class, section, class_roll, class_id, section_id, academic_session_id, gender, date_of_birth, religion, father_name, mother_name, blood_group, phone, address, password"
		}
		_, err = tx.Exec(fmt.Sprintf(`
			CREATE TABLE students_new (
				id                  INTEGER PRIMARY KEY AUTOINCREMENT,
				roll                TEXT    NOT NULL,
				name                TEXT    NOT NULL,
				class               INTEGER NOT NULL,
				section             INTEGER NOT NULL,
				class_roll          INTEGER NOT NULL,
				class_id            INTEGER REFERENCES classes(id) ON DELETE SET NULL,
				section_id          INTEGER REFERENCES sections(id) ON DELETE SET NULL,
				academic_session_id INTEGER REFERENCES academic_sessions(id) ON DELETE SET NULL,
				gender              TEXT    NOT NULL DEFAULT 'Male',
				date_of_birth       TEXT    NOT NULL DEFAULT '',
				religion            TEXT    NOT NULL DEFAULT '',
				father_name         TEXT    NOT NULL DEFAULT '',
				mother_name         TEXT    NOT NULL DEFAULT '',
				blood_group         TEXT    NOT NULL DEFAULT '',
				phone               TEXT    NOT NULL DEFAULT '',
				address             TEXT    NOT NULL DEFAULT '',
				password            TEXT    NOT NULL DEFAULT '',
				UNIQUE (academic_session_id, roll),
				UNIQUE (academic_session_id, class, section, class_roll)
			);
			INSERT INTO students_new (%s)
			SELECT %s FROM students;
			DROP TABLE students;
			ALTER TABLE students_new RENAME TO students;
			CREATE INDEX IF NOT EXISTS idx_students_roll ON students(roll);
			CREATE INDEX IF NOT EXISTS idx_students_class_section ON students(class, section);
			CREATE INDEX IF NOT EXISTS idx_students_session_class_section ON students(academic_session_id, class_id, section_id);
		`, insertCols, insertCols))
		if err != nil {
			tx.Rollback()
			log.Fatal("failed to upgrade students table: ", err)
		}
		if err := tx.Commit(); err != nil {
			log.Fatal(err)
		}
		if _, err := sqlConn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
			log.Fatal(err)
		}
	}
	conn.Exec("CREATE INDEX IF NOT EXISTS idx_students_session_class_section ON students(academic_session_id, class_id, section_id)")

	// Upgrade teachers table columns for authentication and status.
	teacherCols := []struct {
		col string
		ddl string
	}{
		{"teacher_code", "ALTER TABLE teachers ADD COLUMN teacher_code TEXT"},
		{"phone", "ALTER TABLE teachers ADD COLUMN phone TEXT NOT NULL DEFAULT ''"},
		{"password_hash", "ALTER TABLE teachers ADD COLUMN password_hash TEXT NOT NULL DEFAULT ''"},
		{"is_active", "ALTER TABLE teachers ADD COLUMN is_active INTEGER NOT NULL DEFAULT 1"},
		{"created_at", "ALTER TABLE teachers ADD COLUMN created_at TEXT NOT NULL DEFAULT ''"},
		{"updated_at", "ALTER TABLE teachers ADD COLUMN updated_at TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range teacherCols {
		if !hasColumn(conn, "teachers", c.col) {
			if _, err := conn.Exec(c.ddl); err != nil {
				log.Fatal("failed to add teachers.", c.col, ": ", err)
			}
		}
	}
	conn.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_teachers_code ON teachers(teacher_code)")

	// Upgrade attendance table for face recognition sessions, verification methods, and edit tracking (preserving all existing records).
	attendanceCols := []struct {
		col string
		ddl string
	}{
		{"attendance_session_id", "ALTER TABLE attendance ADD COLUMN attendance_session_id INTEGER REFERENCES attendance_sessions(id) ON DELETE SET NULL"},
		{"verification_method", "ALTER TABLE attendance ADD COLUMN verification_method TEXT NOT NULL DEFAULT 'MANUAL'"},
		{"verified_at", "ALTER TABLE attendance ADD COLUMN verified_at TEXT NOT NULL DEFAULT ''"},
		{"modified_by", "ALTER TABLE attendance ADD COLUMN modified_by INTEGER REFERENCES teachers(id) ON DELETE SET NULL"},
	}
	for _, c := range attendanceCols {
		if !hasColumn(conn, "attendance", c.col) {
			if _, err := conn.Exec(c.ddl); err != nil {
				log.Fatal("failed to add attendance.", c.col, ": ", err)
			}
		}
	}
	conn.Exec("DROP INDEX IF EXISTS idx_attendance_unique")
	conn.Exec("CREATE INDEX IF NOT EXISTS idx_attendance_session_id ON attendance(attendance_session_id)")
	conn.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_session_student ON attendance(attendance_session_id, student_id) WHERE attendance_session_id IS NOT NULL")
	conn.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_manual_unique ON attendance(student_id, attendance_date, academic_session_id, COALESCE(subject_id, 0), COALESCE(teacher_id, 0)) WHERE attendance_session_id IS NULL")

	// Upgrade attendance_sessions table with duration_minutes and finalization tracking.
	attSesCols := []struct {
		col string
		ddl string
	}{
		{"duration_minutes", "ALTER TABLE attendance_sessions ADD COLUMN duration_minutes INTEGER NOT NULL DEFAULT 10"},
		{"finalized", "ALTER TABLE attendance_sessions ADD COLUMN finalized INTEGER NOT NULL DEFAULT 0"},
		{"finalized_at", "ALTER TABLE attendance_sessions ADD COLUMN finalized_at TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range attSesCols {
		if !hasColumn(conn, "attendance_sessions", c.col) {
			if _, err := conn.Exec(c.ddl); err != nil {
				log.Fatal("failed to add attendance_sessions.", c.col, ": ", err)
			}
		}
	}
}

// seedAcademicDefaults ensures sessions, classes, sections, subjects, teacher credentials,
// student class assignments, examinations, and permission settings exist.
func seedAcademicDefaults(conn *sql.DB) {
	tx, err := conn.Begin()
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()

	// 1. Ensure at least one active academic session
	var sessionCount int
	tx.QueryRow("SELECT COUNT(*) FROM academic_sessions").Scan(&sessionCount)
	if sessionCount == 0 {
		if _, err := tx.Exec(`INSERT INTO academic_sessions (name, start_date, end_date, is_active) VALUES
			('2026-2027', '2026-01-01', '2027-03-31', 1)`); err != nil {
			log.Fatal(err)
		}
	}
	var activeSessionID int
	err = tx.QueryRow("SELECT id FROM academic_sessions WHERE is_active = 1 ORDER BY id DESC LIMIT 1").Scan(&activeSessionID)
	if err != nil {
		tx.QueryRow("SELECT id FROM academic_sessions ORDER BY id DESC LIMIT 1").Scan(&activeSessionID)
		if activeSessionID > 0 {
			tx.Exec("UPDATE academic_sessions SET is_active = 1 WHERE id = ?", activeSessionID)
		}
	}

	// 2. Ensure classes 3..10 (and any class present in students) exist
	classCodes := map[int]bool{}
	for c := 3; c <= 10; c++ {
		classCodes[c] = true
	}
	rows, err := tx.Query("SELECT DISTINCT class FROM students")
	if err == nil {
		for rows.Next() {
			var c int
			rows.Scan(&c)
			classCodes[c] = true
		}
		rows.Close()
	}
	for c := range classCodes {
		tx.Exec("INSERT OR IGNORE INTO classes (code, name) VALUES (?, ?)", c, fmt.Sprintf("Class %d", c))
	}

	// 3. Ensure sections A (1) and B (2) exist for each class (plus any section present in students)
	classIDs := []struct {
		id, code int
	}{}
	cRows, err := tx.Query("SELECT id, code FROM classes ORDER BY code")
	if err != nil {
		log.Fatal(err)
	}
	for cRows.Next() {
		var id, code int
		cRows.Scan(&id, &code)
		classIDs = append(classIDs, struct{ id, code int }{id, code})
	}
	cRows.Close()

	for _, cl := range classIDs {
		var secCount int
		tx.QueryRow("SELECT COUNT(*) FROM sections WHERE class_id = ?", cl.id).Scan(&secCount)
		if secCount == 0 {
			tx.Exec("INSERT OR IGNORE INTO sections (class_id, code, name) VALUES (?, 1, 'Section A')", cl.id)
			tx.Exec("INSERT OR IGNORE INTO sections (class_id, code, name) VALUES (?, 2, 'Section B')", cl.id)
		}
		sRows, err := tx.Query("SELECT DISTINCT section FROM students WHERE class = ?", cl.code)
		if err == nil {
			var extra []int
			for sRows.Next() {
				var sc int
				sRows.Scan(&sc)
				extra = append(extra, sc)
			}
			sRows.Close()
			for _, sc := range extra {
				label := sectionLabel(sc)
				tx.Exec("INSERT OR IGNORE INTO sections (class_id, code, name) VALUES (?, ?, ?)", cl.id, sc, label)
			}
		}
	}

	// 4. Seed subjects and class_subjects if subjects table is empty
	var subjCount int
	tx.QueryRow("SELECT COUNT(*) FROM subjects").Scan(&subjCount)
	if subjCount == 0 {
		subjectCodes := map[string]string{
			"Bangla":                      "BAN",
			"English":                     "ENG",
			"Mathematics":                 "MAT",
			"Science":                     "SCI",
			"Bangladesh & Global Studies": "BGS",
			"ICT":                         "ICT",
			"Religion & Moral Education":  "RME",
			"Physics":                     "PHY",
			"Chemistry":                   "CHE",
			"Biology":                     "BIO",
		}
		for name, code := range subjectCodes {
			tx.Exec("INSERT OR IGNORE INTO subjects (name, code) VALUES (?, ?)", name, code)
		}
		for _, cl := range classIDs {
			for _, subName := range defaultSubjectsFor(cl.code) {
				var subID int
				if tx.QueryRow("SELECT id FROM subjects WHERE name = ?", subName).Scan(&subID) == nil {
					tx.Exec("INSERT OR IGNORE INTO class_subjects (class_id, subject_id) VALUES (?, ?)", cl.id, subID)
				}
			}
		}
	}

	// 5. Sync students -> student_class_assignments for active session
	if activeSessionID > 0 {
		type stuRow struct {
			id, class, section, classRoll int
		}
		var stus []stuRow
		stRows, err := tx.Query("SELECT id, class, section, class_roll FROM students")
		if err == nil {
			for stRows.Next() {
				var r stuRow
				stRows.Scan(&r.id, &r.class, &r.section, &r.classRoll)
				stus = append(stus, r)
			}
			stRows.Close()
		}
		for _, st := range stus {
			var classID, sectionID int
			tx.QueryRow("SELECT id FROM classes WHERE code = ?", st.class).Scan(&classID)
			tx.QueryRow("SELECT id FROM sections WHERE class_id = ? AND code = ?", classID, st.section).Scan(&sectionID)
			if classID > 0 && sectionID > 0 {
				tx.Exec(`UPDATE students SET class_id = COALESCE(class_id, ?), section_id = COALESCE(section_id, ?),
					academic_session_id = COALESCE(academic_session_id, ?) WHERE id = ?`,
					classID, sectionID, activeSessionID, st.id)
				tx.Exec(`INSERT OR IGNORE INTO student_class_assignments
					(student_id, class_id, section_id, academic_session_id, class_roll, is_current)
					VALUES (?, ?, ?, ?, ?, 1)`,
					st.id, classID, sectionID, activeSessionID, st.classRoll)
			}
		}
	}

	// 5b. Enroll students into default class_subjects AND any existing teacher_subject_assignments
	// for their class/section ONLY if they have no course enrollments yet for that session.
	tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
		SELECT sca.student_id, cs.subject_id, sca.class_id, sca.section_id, sca.academic_session_id
		FROM student_class_assignments sca
		JOIN class_subjects cs ON cs.class_id = sca.class_id
		WHERE NOT EXISTS (
			SELECT 1 FROM student_subject_assignments ssa
			WHERE ssa.student_id = sca.student_id AND ssa.academic_session_id = sca.academic_session_id
		)`)
	tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
		SELECT sca.student_id, tsa.subject_id, sca.class_id, sca.section_id, sca.academic_session_id
		FROM student_class_assignments sca
		JOIN teacher_subject_assignments tsa
		  ON tsa.academic_session_id = sca.academic_session_id
		 AND tsa.class_id = sca.class_id
		 AND tsa.section_id = sca.section_id
		WHERE NOT EXISTS (
			SELECT 1 FROM student_subject_assignments ssa
			WHERE ssa.student_id = sca.student_id AND ssa.subject_id = tsa.subject_id AND ssa.academic_session_id = sca.academic_session_id
		)
		AND (SELECT COUNT(*) FROM student_subject_assignments ssa2
			 WHERE ssa2.academic_session_id = sca.academic_session_id AND ssa2.class_id = sca.class_id
			   AND ssa2.section_id = sca.section_id AND ssa2.subject_id = tsa.subject_id) = 0`)

	// 6. Ensure existing teachers have teacher_code and bcrypt password_hash
	type tchRow struct {
		id           int
		code, pwHash string
	}
	var tchs []tchRow
	tRows, err := tx.Query("SELECT id, COALESCE(teacher_code, ''), COALESCE(password_hash, '') FROM teachers ORDER BY id")
	if err == nil {
		for tRows.Next() {
			var r tchRow
			tRows.Scan(&r.id, &r.code, &r.pwHash)
			tchs = append(tchs, r)
		}
		tRows.Close()
	}
	var defaultHash string
	for _, t := range tchs {
		if t.code == "" {
			code := fmt.Sprintf("TCH-%04d", t.id)
			tx.Exec("UPDATE teachers SET teacher_code = ?, created_at = COALESCE(NULLIF(created_at, ''), datetime('now')), updated_at = COALESCE(NULLIF(updated_at, ''), datetime('now')) WHERE id = ?", code, t.id)
		}
		if t.pwHash == "" {
			if defaultHash == "" {
				h, err := hashBcrypt("teacher123")
				if err != nil {
					log.Fatal(err)
				}
				defaultHash = h
			}
			tx.Exec("UPDATE teachers SET password_hash = ? WHERE id = ?", defaultHash, t.id)
		}
	}

	// 7. Ensure default examinations exist for the active session
	if activeSessionID > 0 {
		var exCount int
		tx.QueryRow("SELECT COUNT(*) FROM examinations WHERE academic_session_id = ?", activeSessionID).Scan(&exCount)
		if exCount == 0 {
			defaults := []struct {
				name, examType, held string
				maxMarks             int
			}{
				{"Class Test 1", "Class Test", "2026", 20},
				{"Quiz 1", "Quiz", "2026", 20},
				{"Assignment 1", "Assignment", "2026", 25},
				{"Midterm Examination", "Midterm Examination", "June 2026", 100},
				{"Final Examination", "Final Examination", "December 2026", 100},
			}
			for _, d := range defaults {
				tx.Exec(`INSERT OR IGNORE INTO examinations (name, exam_type, academic_session_id, held, max_marks)
					VALUES (?, ?, ?, ?, ?)`, d.name, d.examType, activeSessionID, d.held, d.maxMarks)
			}
		}
	}

	// 8. Default permission and biometric settings
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('teacher_can_edit_attendance', '1')")
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('teacher_can_edit_marks', '1')")
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('biometric_attendance_enabled', '1')")
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('biometric_retention_days', '365')")
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('biometric_match_threshold', '0.55')")
	tx.Exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('biometric_max_retries', '5')")

	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}
}

func sectionLabel(code int) string {
	if code >= 1 && code <= 26 {
		return fmt.Sprintf("Section %c", 'A'+code-1)
	}
	return fmt.Sprintf("Section %d", code)
}
