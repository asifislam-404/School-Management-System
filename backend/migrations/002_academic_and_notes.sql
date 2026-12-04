CREATE TABLE IF NOT EXISTS classes (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(150) NOT NULL UNIQUE,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sections (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 class_id BIGINT UNSIGNED NOT NULL,
 name VARCHAR(150) NOT NULL,
 UNIQUE (class_id, name),
 UNIQUE (class_id, id),
 FOREIGN KEY (class_id) REFERENCES classes(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS subjects (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(150) NOT NULL UNIQUE,
 code VARCHAR(50) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS student_profiles (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT UNSIGNED NOT NULL UNIQUE,
 class_id BIGINT UNSIGNED NOT NULL,
 section_id BIGINT UNSIGNED NOT NULL,
 roll_no VARCHAR(50) NOT NULL,
 INDEX (class_id, section_id),
 INDEX (section_id),
 FOREIGN KEY (user_id) REFERENCES users(id),
 FOREIGN KEY (class_id) REFERENCES classes(id),
 FOREIGN KEY (class_id, section_id) REFERENCES sections(class_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS teacher_allocations (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 teacher_id BIGINT UNSIGNED NOT NULL,
 class_id BIGINT UNSIGNED NOT NULL,
 section_id BIGINT UNSIGNED NOT NULL,
 subject_id BIGINT UNSIGNED NOT NULL,
 UNIQUE (teacher_id, class_id, section_id, subject_id),
 INDEX (class_id, section_id),
 INDEX (section_id),
 INDEX (subject_id),
 FOREIGN KEY (teacher_id) REFERENCES users(id),
 FOREIGN KEY (class_id) REFERENCES classes(id),
 FOREIGN KEY (class_id, section_id) REFERENCES sections(class_id, id),
 FOREIGN KEY (subject_id) REFERENCES subjects(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS class_notes (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 title VARCHAR(200) NOT NULL,
 file_name VARCHAR(255) NOT NULL,
 file_path VARCHAR(255) NOT NULL UNIQUE,
 uploaded_by BIGINT UNSIGNED NOT NULL,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 INDEX (allocation_id),
 INDEX (uploaded_by),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id),
 FOREIGN KEY (uploaded_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
