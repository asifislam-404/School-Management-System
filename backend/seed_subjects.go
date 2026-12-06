package main

import (
	"context"
	"database/sql"
	"strconv"

	"school/backend/models"
)

var schoolSubjects = []struct{ name, code string }{
	{"Bangla", "BAN"}, {"English", "ENG"}, {"Mathematics", "MATH"},
	{"Elementary Science", "ESCI"}, {"Bangladesh and Global Studies", "BGS"},
	{"Religion & Moral Education", "RME"}, {"General Science", "GSCI"}, {"ICT", "ICT"},
	{"Agriculture Studies", "AGRI"}, {"Bangla 1st Paper", "BAN1"}, {"Bangla 2nd Paper", "BAN2"},
	{"English 1st Paper", "ENG1"}, {"English 2nd Paper", "ENG2"}, {"Physics", "PHY"},
	{"Chemistry", "CHEM"}, {"Biology", "BIO"}, {"Higher Mathematics", "HMATH"},
	{"History of Bangladesh & World Civilization", "HIST"}, {"Geography & Environment", "GEO"},
	{"Civics & Citizenship", "CIV"}, {"Economics", "ECON"}, {"Accounting", "ACC"},
	{"Finance & Banking", "FIN"}, {"Business Entrepreneurship", "BUS"},
}

var schoolCurriculum = []struct {
	first, last int
	group       string
	subjects    []string
	optional    string
}{
	{1, 2, "", []string{"Bangla", "English", "Mathematics"}, ""},
	{3, 5, "", []string{"Bangla", "English", "Mathematics", "Elementary Science", "Bangladesh and Global Studies", "Religion & Moral Education"}, ""},
	{6, 8, "", []string{"Bangla", "English", "Mathematics", "General Science", "Bangladesh and Global Studies", "ICT", "Religion & Moral Education", "Agriculture Studies"}, "Agriculture Studies"},
	{9, 9, "", []string{"Bangla 1st Paper", "Bangla 2nd Paper", "English 1st Paper", "English 2nd Paper", "Mathematics", "ICT", "Religion & Moral Education"}, ""},
	{9, 9, models.GroupScience, []string{"Physics", "Chemistry", "Biology", "Bangladesh and Global Studies", "Higher Mathematics"}, "Higher Mathematics"},
	{9, 9, models.GroupArts, []string{"History of Bangladesh & World Civilization", "Geography & Environment", "Civics & Citizenship", "General Science", "Economics"}, "Economics"},
	{9, 9, models.GroupCommerce, []string{"Accounting", "Finance & Banking", "Business Entrepreneurship", "General Science", "Agriculture Studies"}, "Agriculture Studies"},
}

func seedSchoolSubjects(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Seed once so later changes made in Academic setup survive restarts.
	result, err := tx.ExecContext(ctx, "INSERT IGNORE INTO seed_history (name) VALUES (?)", "school_curriculum_1_to_9")
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	for grade := 1; grade <= 9; grade++ {
		if _, err := tx.ExecContext(ctx, "INSERT INTO classes (name) VALUES (?) ON DUPLICATE KEY UPDATE id = id", "Class "+strconv.Itoa(grade)); err != nil {
			return err
		}
	}
	for _, subject := range schoolSubjects {
		if _, err := tx.ExecContext(ctx, "INSERT INTO subjects (name, code) VALUES (?, ?) ON DUPLICATE KEY UPDATE id = id", subject.name, subject.code); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, name FROM classes")
	if err != nil {
		return err
	}
	defer rows.Close()
	classIDs := make(map[int][]uint64)
	for rows.Next() {
		var classID uint64
		var name string
		if err := rows.Scan(&classID, &name); err != nil {
			return err
		}
		grade := models.AdmissionGrade(name)
		classIDs[grade] = append(classIDs[grade], classID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, subjects := range schoolCurriculum {
		for grade := subjects.first; grade <= subjects.last; grade++ {
			for _, classID := range classIDs[grade] {
				for _, name := range subjects.subjects {
					if _, err := tx.ExecContext(ctx, `INSERT INTO class_subjects (class_id, subject_id, academic_group, is_optional)
 SELECT ?, id, NULLIF(?, ''), ? FROM subjects WHERE name = ? ON DUPLICATE KEY UPDATE is_optional = class_subjects.is_optional`,
						classID, subjects.group, name == subjects.optional, name); err != nil {
						return err
					}
				}
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO teacher_subjects (teacher_id, subject_id)
 SELECT id, teacher_subject_id FROM users WHERE role = ? AND teacher_subject_id IS NOT NULL
 UNION SELECT a.teacher_id, a.subject_id FROM teacher_allocations a JOIN users u ON u.id = a.teacher_id WHERE u.role = ?`, models.Teacher, models.Teacher); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET teacher_subject_id = NULL WHERE role = ? AND teacher_subject_id IS NOT NULL", models.Teacher); err != nil {
		return err
	}
	return tx.Commit()
}
