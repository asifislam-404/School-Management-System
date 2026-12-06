UPDATE student_admissions SET academic_group = CASE academic_group
 WHEN 'Humanities' THEN 'Arts' WHEN 'Business Studies' THEN 'Commerce' ELSE NULL END
 WHERE academic_group IN ('Humanities','Business Studies','');

ALTER TABLE student_admissions MODIFY COLUMN academic_group ENUM('Science','Arts','Commerce') NULL;
