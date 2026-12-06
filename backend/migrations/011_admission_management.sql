ALTER TABLE student_admissions
  MODIFY COLUMN academic_group VARCHAR(20) NULL,
  ADD COLUMN class_id BIGINT UNSIGNED NULL,
  ADD COLUMN document_path VARCHAR(80) NULL,
  ADD COLUMN created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  ADD COLUMN updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  ADD INDEX (class_id, section_id),
  ADD INDEX (admission_status),
  ADD FOREIGN KEY (class_id) REFERENCES classes(id),
  ADD FOREIGN KEY (class_id, section_id) REFERENCES sections(class_id, id);
