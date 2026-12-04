CREATE TABLE IF NOT EXISTS class_routine (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 weekday TINYINT UNSIGNED NOT NULL,
 starts_at TIME NOT NULL,
 ends_at TIME NOT NULL,
 UNIQUE (allocation_id, weekday, starts_at),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS school_notices (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 class_id BIGINT UNSIGNED NOT NULL,
 section_id BIGINT UNSIGNED,
 title VARCHAR(150) NOT NULL,
 message TEXT NOT NULL,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 INDEX (class_id, section_id),
 INDEX (section_id),
 FOREIGN KEY (class_id) REFERENCES classes(id),
 FOREIGN KEY (class_id, section_id) REFERENCES sections(class_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS homework (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 title VARCHAR(150) NOT NULL,
 instructions TEXT NOT NULL,
 due_at DATETIME NOT NULL,
 INDEX (allocation_id),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS homework_submissions (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 homework_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 file_name VARCHAR(255) NOT NULL,
 file_content MEDIUMBLOB NOT NULL,
 submitted_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 feedback TEXT,
 UNIQUE (homework_id, student_id),
 INDEX (student_id),
 FOREIGN KEY (homework_id) REFERENCES homework(id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS report_marks (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 term VARCHAR(80) NOT NULL,
 score SMALLINT UNSIGNED NOT NULL,
 max_score SMALLINT UNSIGNED NOT NULL,
 UNIQUE (allocation_id, student_id, term),
 INDEX (student_id),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
