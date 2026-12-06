ALTER TABLE users
  ADD COLUMN teacher_subject_id BIGINT UNSIGNED NULL,
  ADD INDEX (teacher_subject_id),
  ADD FOREIGN KEY (teacher_subject_id) REFERENCES subjects(id);
