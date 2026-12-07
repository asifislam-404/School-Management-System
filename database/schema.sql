-- Terasree Kali Narayan Institution: database tables (SQLite)
-- The Go server runs this file when it starts (every table uses IF NOT EXISTS).

CREATE TABLE IF NOT EXISTS academic_sessions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT    NOT NULL UNIQUE, -- e.g. "2026-2027"
	start_date TEXT    NOT NULL DEFAULT '',
	end_date   TEXT    NOT NULL DEFAULT '',
	is_active  INTEGER NOT NULL DEFAULT 0,
	created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS classes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	code       INTEGER NOT NULL UNIQUE, -- numeric level, e.g. 3..10
	name       TEXT    NOT NULL UNIQUE, -- e.g. "Class 6"
	created_at TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS sections (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	class_id   INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	code       INTEGER NOT NULL,        -- 1, 2, 3...
	name       TEXT    NOT NULL,        -- e.g. "Section A", "Section B", "Section C"
	created_at TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (class_id, code),
	UNIQUE (class_id, name)
);

CREATE TABLE IF NOT EXISTS subjects (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT    NOT NULL UNIQUE,
	code       TEXT    NOT NULL DEFAULT '',
	created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS class_subjects (
	class_id   INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	subject_id INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
	PRIMARY KEY (class_id, subject_id)
);

CREATE TABLE IF NOT EXISTS students (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	roll                TEXT    NOT NULL,  -- class code + section code + roll, e.g. 090103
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
	password            TEXT    NOT NULL DEFAULT '',  -- salted hash; empty means the roll number is the password
	UNIQUE (academic_session_id, roll),
	UNIQUE (academic_session_id, class, section, class_roll)
);

CREATE TABLE IF NOT EXISTS student_class_assignments (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id          INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE RESTRICT,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE RESTRICT,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE RESTRICT,
	class_roll          INTEGER NOT NULL,
	is_current          INTEGER NOT NULL DEFAULT 1,
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (student_id, academic_session_id),
	UNIQUE (academic_session_id, class_id, section_id, class_roll)
);

CREATE TABLE IF NOT EXISTS student_subject_assignments (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id          INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	subject_id          INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	teacher_id          INTEGER REFERENCES teachers(id) ON DELETE SET NULL,
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (student_id, subject_id, academic_session_id)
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
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	teacher_code  TEXT    UNIQUE,
	name          TEXT    NOT NULL,
	designation   TEXT    NOT NULL,
	subject       TEXT    NOT NULL,
	qualification TEXT    NOT NULL,
	email         TEXT    NOT NULL DEFAULT '',
	phone         TEXT    NOT NULL DEFAULT '',
	password_hash TEXT    NOT NULL DEFAULT '',
	is_active     INTEGER NOT NULL DEFAULT 1,
	created_at    TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS teacher_sessions (
	token      TEXT PRIMARY KEY,
	teacher_id INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
	created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS teacher_class_assignments (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	teacher_id          INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	is_class_teacher    INTEGER NOT NULL DEFAULT 0,
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (teacher_id, class_id, section_id, academic_session_id)
);

CREATE TABLE IF NOT EXISTS teacher_subject_assignments (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	teacher_id          INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	subject_id          INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (teacher_id, class_id, section_id, subject_id, academic_session_id)
);

CREATE TABLE IF NOT EXISTS attendance_sessions (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	session_code        TEXT    NOT NULL UNIQUE,
	teacher_id          INTEGER NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	subject_id          INTEGER REFERENCES subjects(id) ON DELETE SET NULL,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	attendance_date     TEXT    NOT NULL, -- YYYY-MM-DD
	duration_minutes    INTEGER NOT NULL DEFAULT 10,
	start_time          TEXT    NOT NULL DEFAULT (datetime('now')),
	end_time            TEXT    NOT NULL DEFAULT '',
	expires_at          TEXT    NOT NULL DEFAULT '',
	status              TEXT    NOT NULL CHECK (status IN ('ACTIVE', 'PAUSED', 'STOPPED', 'EXPIRED')),
	finalized           INTEGER NOT NULL DEFAULT 0,
	finalized_at        TEXT    NOT NULL DEFAULT '',
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at          TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS attendance (
	id                    INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id            INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	class_id              INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id            INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	teacher_id            INTEGER REFERENCES teachers(id) ON DELETE SET NULL,
	subject_id            INTEGER REFERENCES subjects(id) ON DELETE SET NULL,
	academic_session_id   INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	attendance_session_id INTEGER REFERENCES attendance_sessions(id) ON DELETE SET NULL,
	attendance_date       TEXT    NOT NULL, -- YYYY-MM-DD
	status                TEXT    NOT NULL CHECK (status IN ('Present', 'Absent', 'Late', 'Leave')),
	verification_method   TEXT    NOT NULL DEFAULT 'MANUAL',
	verified_at           TEXT    NOT NULL DEFAULT '',
	modified_by           INTEGER REFERENCES teachers(id) ON DELETE SET NULL,
	remarks               TEXT    NOT NULL DEFAULT '',
	taken_by_admin        INTEGER NOT NULL DEFAULT 0,
	created_at            TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at            TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS attendance_edit_history (
	id                    INTEGER PRIMARY KEY AUTOINCREMENT,
	attendance_id         INTEGER NOT NULL REFERENCES attendance(id) ON DELETE CASCADE,
	student_id            INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	attendance_session_id INTEGER REFERENCES attendance_sessions(id) ON DELETE SET NULL,
	teacher_id            INTEGER REFERENCES teachers(id) ON DELETE SET NULL,
	edited_by_role        TEXT    NOT NULL DEFAULT 'TEACHER',
	edited_by_label       TEXT    NOT NULL DEFAULT '',
	previous_status       TEXT    NOT NULL DEFAULT '',
	new_status            TEXT    NOT NULL,
	previous_method       TEXT    NOT NULL DEFAULT '',
	new_method            TEXT    NOT NULL DEFAULT '',
	remarks               TEXT    NOT NULL DEFAULT '',
	edited_at             TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS student_face_profiles (
	id                      INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id              INTEGER NOT NULL UNIQUE REFERENCES students(id) ON DELETE CASCADE,
	encrypted_face_template TEXT    NOT NULL DEFAULT '',
	template_version        TEXT    NOT NULL DEFAULT 'faceapi-128d-v1',
	embedding_dim           INTEGER NOT NULL DEFAULT 128,
	consent_status          TEXT    NOT NULL CHECK (consent_status IN ('GRANTED', 'WITHDRAWN', 'PENDING_DELETE', 'DELETED')),
	consent_text_version    TEXT    NOT NULL DEFAULT 'v1',
	consent_given_at        TEXT    NOT NULL DEFAULT '',
	consent_withdrawn_at    TEXT    NOT NULL DEFAULT '',
	is_underage             INTEGER NOT NULL DEFAULT 0,
	guardian_consent        INTEGER NOT NULL DEFAULT 0,
	guardian_name           TEXT    NOT NULL DEFAULT '',
	guardian_relation       TEXT    NOT NULL DEFAULT '',
	guardian_consent_at     TEXT    NOT NULL DEFAULT '',
	retention_expires_at    TEXT    NOT NULL DEFAULT '',
	is_active               INTEGER NOT NULL DEFAULT 1,
	registration_date       TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at              TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS biometric_deletion_requests (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id   INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	reason       TEXT    NOT NULL DEFAULT '',
	status       TEXT    NOT NULL CHECK (status IN ('PENDING', 'COMPLETED', 'REJECTED')),
	requested_at TEXT    NOT NULL DEFAULT (datetime('now')),
	processed_at TEXT    NOT NULL DEFAULT '',
	admin_notes  TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS audit_logs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	actor_role  TEXT    NOT NULL,
	actor_id    INTEGER NOT NULL DEFAULT 0,
	actor_label TEXT    NOT NULL DEFAULT '',
	action      TEXT    NOT NULL,
	entity_type TEXT    NOT NULL DEFAULT '',
	entity_id   INTEGER NOT NULL DEFAULT 0,
	details     TEXT    NOT NULL DEFAULT '',
	created_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS examinations (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	name                TEXT    NOT NULL,
	exam_type           TEXT    NOT NULL CHECK (exam_type IN ('Class Test', 'Quiz', 'Assignment', 'Midterm Examination', 'Final Examination')),
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	held                TEXT    NOT NULL DEFAULT '',
	max_marks           INTEGER NOT NULL DEFAULT 100 CHECK (max_marks > 0),
	legacy_exam_id      INTEGER REFERENCES exams(id) ON DELETE SET NULL,
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (name, exam_type, academic_session_id)
);

CREATE TABLE IF NOT EXISTS examination_marks (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	examination_id      INTEGER NOT NULL REFERENCES examinations(id) ON DELETE CASCADE,
	student_id          INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
	class_id            INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	section_id          INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	subject_id          INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
	teacher_id          INTEGER REFERENCES teachers(id) ON DELETE SET NULL,
	academic_session_id INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
	obtained_marks      REAL    NOT NULL CHECK (obtained_marks >= 0),
	max_marks           INTEGER NOT NULL DEFAULT 100,
	percentage          REAL    NOT NULL DEFAULT 0,
	grade               TEXT    NOT NULL DEFAULT '',
	grade_point         REAL    NOT NULL DEFAULT 0,
	remarks             TEXT    NOT NULL DEFAULT '',
	created_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	updated_at          TEXT    NOT NULL DEFAULT (datetime('now')),
	UNIQUE (examination_id, student_id, subject_id)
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

CREATE INDEX IF NOT EXISTS idx_students_roll ON students(roll);
CREATE INDEX IF NOT EXISTS idx_students_class_section ON students(class, section);
CREATE INDEX IF NOT EXISTS idx_sca_session_class_section ON student_class_assignments(academic_session_id, class_id, section_id);
CREATE INDEX IF NOT EXISTS idx_ssa_student_session ON student_subject_assignments(student_id, academic_session_id);
CREATE INDEX IF NOT EXISTS idx_ssa_course_lookup ON student_subject_assignments(academic_session_id, class_id, section_id, subject_id);
CREATE INDEX IF NOT EXISTS idx_tca_teacher_session ON teacher_class_assignments(teacher_id, academic_session_id);
CREATE INDEX IF NOT EXISTS idx_tsa_teacher_session ON teacher_subject_assignments(teacher_id, academic_session_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_session_student ON attendance(attendance_session_id, student_id) WHERE attendance_session_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_manual_unique ON attendance(student_id, attendance_date, academic_session_id, COALESCE(subject_id, 0), COALESCE(teacher_id, 0)) WHERE attendance_session_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_section_date ON attendance(academic_session_id, class_id, section_id, attendance_date);
CREATE INDEX IF NOT EXISTS idx_attendance_student ON attendance(student_id, academic_session_id, attendance_date);
CREATE INDEX IF NOT EXISTS idx_att_sessions_lookup ON attendance_sessions(academic_session_id, class_id, section_id, status);
CREATE INDEX IF NOT EXISTS idx_att_sessions_teacher ON attendance_sessions(teacher_id, status, attendance_date);
CREATE INDEX IF NOT EXISTS idx_att_edit_hist_att ON attendance_edit_history(attendance_id, edited_at);
CREATE INDEX IF NOT EXISTS idx_att_edit_hist_stu ON attendance_edit_history(student_id, edited_at);
CREATE INDEX IF NOT EXISTS idx_face_profiles_consent ON student_face_profiles(consent_status, is_active);
CREATE INDEX IF NOT EXISTS idx_biometric_del_status ON biometric_deletion_requests(status, requested_at);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs(action, created_at);
CREATE INDEX IF NOT EXISTS idx_exam_marks_lookup ON examination_marks(academic_session_id, class_id, section_id, examination_id, subject_id);
CREATE INDEX IF NOT EXISTS idx_exam_marks_student ON examination_marks(student_id, academic_session_id);
