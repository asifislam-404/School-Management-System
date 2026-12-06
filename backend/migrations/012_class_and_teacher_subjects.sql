CREATE TABLE IF NOT EXISTS class_subjects (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 class_id BIGINT UNSIGNED NOT NULL,
 subject_id BIGINT UNSIGNED NOT NULL,
 academic_group ENUM('Science','Arts','Commerce') NULL,
 group_key VARCHAR(8) GENERATED ALWAYS AS (COALESCE(academic_group, '')) STORED,
 is_optional BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE KEY uq_class_subject_group (class_id, subject_id, group_key),
 INDEX (subject_id),
 FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE,
 FOREIGN KEY (subject_id) REFERENCES subjects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS teacher_subjects (
 teacher_id BIGINT UNSIGNED NOT NULL,
 subject_id BIGINT UNSIGNED NOT NULL,
 PRIMARY KEY (teacher_id, subject_id),
 INDEX (subject_id),
 FOREIGN KEY (teacher_id) REFERENCES users(id) ON DELETE CASCADE,
 FOREIGN KEY (subject_id) REFERENCES subjects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS seed_history (
 name VARCHAR(80) PRIMARY KEY
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
