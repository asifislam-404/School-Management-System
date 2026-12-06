-- Terasree Kali Narayan Institution: database tables (SQLite)
-- The Go server runs this file when it starts (every table uses IF NOT EXISTS).

CREATE TABLE IF NOT EXISTS students (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	roll          TEXT    NOT NULL UNIQUE,  -- class code + section code + roll, e.g. 090103
	name          TEXT    NOT NULL,
	class         INTEGER NOT NULL CHECK (class BETWEEN 3 AND 10),
	section       INTEGER NOT NULL CHECK (section IN (1, 2)),
	class_roll    INTEGER NOT NULL,
	gender        TEXT    NOT NULL DEFAULT 'Male',
	date_of_birth TEXT    NOT NULL DEFAULT '',
	religion      TEXT    NOT NULL DEFAULT '',
	father_name   TEXT    NOT NULL DEFAULT '',
	mother_name   TEXT    NOT NULL DEFAULT '',
	blood_group   TEXT    NOT NULL DEFAULT '',
	phone         TEXT    NOT NULL DEFAULT '',
	address       TEXT    NOT NULL DEFAULT '',
	password      TEXT    NOT NULL DEFAULT '',  -- salted hash; empty means the roll number is the password
	UNIQUE (class, section, class_roll)
);

CREATE TABLE IF NOT EXISTS exams (
	id    INTEGER PRIMARY KEY AUTOINCREMENT,
	name  TEXT NOT NULL,
	held  TEXT NOT NULL          -- month and year, e.g. "June 2026"
);

CREATE TABLE IF NOT EXISTS marks (
	student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	exam_id    INTEGER NOT NULL REFERENCES exams(id)    ON DELETE CASCADE,
	subject    TEXT    NOT NULL,
	obtained   INTEGER NOT NULL CHECK (obtained BETWEEN 0 AND 100),
	PRIMARY KEY (student_id, exam_id, subject)
);

CREATE TABLE IF NOT EXISTS teachers (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	name        TEXT NOT NULL,
	designation TEXT NOT NULL,
	subject     TEXT NOT NULL,
	qualification TEXT NOT NULL,
	email       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS notices (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	title     TEXT NOT NULL,
	body      TEXT NOT NULL,
	category  TEXT NOT NULL,     -- Exam, Holiday, Event, Admission, General
	posted_on TEXT NOT NULL,     -- YYYY-MM-DD
	important INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS admissions (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	student_name TEXT NOT NULL,
	class        INTEGER NOT NULL,
	parent_name  TEXT NOT NULL,
	phone        TEXT NOT NULL,
	message      TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS messages (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	email      TEXT NOT NULL,
	subject    TEXT NOT NULL DEFAULT '',
	message    TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS sessions (
	token      TEXT PRIMARY KEY,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- students who are logged in to the student portal
CREATE TABLE IF NOT EXISTS student_sessions (
	token      TEXT PRIMARY KEY,
	student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
