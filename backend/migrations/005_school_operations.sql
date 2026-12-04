ALTER TABLE users MODIFY COLUMN role ENUM('SUPER_ADMIN','ADMIN','TEACHER','STUDENT','GUARDIAN') NOT NULL;
CREATE TABLE IF NOT EXISTS attendance_sessions (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 school_date DATE NOT NULL,
 started_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 closed_at TIMESTAMP NULL,
 UNIQUE (allocation_id, school_date),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS session_attendance (
 session_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 roll_no VARCHAR(50) NOT NULL,
 status ENUM('ABSENT','PRESENT','LATE') NOT NULL DEFAULT 'ABSENT',
 marked_at TIMESTAMP NULL,
 PRIMARY KEY (session_id, student_id),
 INDEX (student_id),
 FOREIGN KEY (session_id) REFERENCES attendance_sessions(id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS attendance_corrections (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 session_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 corrected_by BIGINT UNSIGNED NOT NULL,
 old_status ENUM('ABSENT','PRESENT','LATE') NOT NULL,
 new_status ENUM('ABSENT','PRESENT','LATE') NOT NULL,
 reason VARCHAR(500) NOT NULL,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 INDEX (session_id, student_id),
 INDEX (student_id),
 INDEX (corrected_by),
 FOREIGN KEY (session_id, student_id) REFERENCES session_attendance(session_id, student_id),
 FOREIGN KEY (corrected_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS academic_years (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(80) NOT NULL UNIQUE,
 starts_on DATE NOT NULL,
 ends_on DATE NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS student_promotions (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 student_id BIGINT UNSIGNED NOT NULL,
 from_year_id BIGINT UNSIGNED NOT NULL,
 to_year_id BIGINT UNSIGNED NOT NULL,
 from_class_id BIGINT UNSIGNED NOT NULL,
 from_section_id BIGINT UNSIGNED NOT NULL,
 from_roll_no VARCHAR(50) NOT NULL,
 to_class_id BIGINT UNSIGNED NOT NULL,
 to_section_id BIGINT UNSIGNED NOT NULL,
 to_roll_no VARCHAR(50) NOT NULL,
 promoted_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 UNIQUE (student_id, from_year_id),
 INDEX (from_year_id),
 INDEX (to_year_id),
 INDEX (from_class_id, from_section_id),
 INDEX (from_section_id),
 INDEX (to_class_id, to_section_id),
 INDEX (to_section_id),
 FOREIGN KEY (student_id) REFERENCES users(id),
 FOREIGN KEY (from_year_id) REFERENCES academic_years(id),
 FOREIGN KEY (to_year_id) REFERENCES academic_years(id),
 FOREIGN KEY (from_class_id, from_section_id) REFERENCES sections(class_id, id),
 FOREIGN KEY (to_class_id, to_section_id) REFERENCES sections(class_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS guardian_students (
 guardian_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 PRIMARY KEY (guardian_id, student_id),
 INDEX (student_id),
 FOREIGN KEY (guardian_id) REFERENCES users(id) ON DELETE CASCADE,
 FOREIGN KEY (student_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
