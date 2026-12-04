CREATE TABLE IF NOT EXISTS face_profiles (
 student_id BIGINT UNSIGNED PRIMARY KEY,
 descriptor JSON NOT NULL,
 FOREIGN KEY (student_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS attendance (
 allocation_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 school_date DATE NOT NULL,
 recorded_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY (allocation_id, student_id, school_date),
 INDEX (student_id),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS assessments (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 allocation_id BIGINT UNSIGNED NOT NULL,
 title VARCHAR(150) NOT NULL,
 questions JSON NOT NULL,
 INDEX (allocation_id),
 FOREIGN KEY (allocation_id) REFERENCES teacher_allocations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS assessment_submissions (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 assessment_id BIGINT UNSIGNED NOT NULL,
 student_id BIGINT UNSIGNED NOT NULL,
 answers JSON NOT NULL,
 mcq_score INT UNSIGNED NOT NULL,
 written_score INT UNSIGNED,
 UNIQUE (assessment_id, student_id),
 INDEX (student_id),
 FOREIGN KEY (assessment_id) REFERENCES assessments(id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS fee_invoices (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 student_id BIGINT UNSIGNED NOT NULL,
 title VARCHAR(150) NOT NULL,
 due_date DATE NOT NULL,
 principal BIGINT NOT NULL,
 principal_paid BIGINT NOT NULL DEFAULT 0,
 fine BIGINT NOT NULL DEFAULT 0,
 fine_paid BIGINT NOT NULL DEFAULT 0,
 fine_assessed BOOLEAN NOT NULL DEFAULT FALSE,
 INDEX (student_id),
 FOREIGN KEY (student_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE IF NOT EXISTS cash_receipts (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 invoice_id BIGINT UNSIGNED NOT NULL,
 cashier_id BIGINT UNSIGNED NOT NULL,
 request_key CHAR(36) NOT NULL UNIQUE,
 amount BIGINT NOT NULL,
 created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 INDEX (invoice_id),
 INDEX (cashier_id),
 FOREIGN KEY (invoice_id) REFERENCES fee_invoices(id),
 FOREIGN KEY (cashier_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
