package handlers

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"school/backend/internal/middleware"
	"school/backend/models"
)

const studentAdmissionJoins = ` FROM users u
 LEFT JOIN student_admissions a ON a.student_id = u.id
 LEFT JOIN student_profiles p ON p.user_id = u.id
 LEFT JOIN classes c ON c.id = p.class_id
 LEFT JOIN classes ac ON ac.id = a.class_id
 LEFT JOIN sections s ON s.id = COALESCE(a.section_id, IF(a.student_id IS NULL, p.section_id, NULL))`

const studentAdmissionSummary = `SELECT u.id, u.full_name, u.email, u.registration_number, u.role, u.created_at,
 a.admission_class, c.name AS current_class_name, ac.name AS admission_class_name, s.name AS section_name,
 COALESCE(a.class_id, IF(a.student_id IS NULL, p.class_id, NULL)) AS class_id, s.id AS section_id,
 COALESCE(a.admission_status, 'APPROVED') AS admission_status`

func (api API) Students(w http.ResponseWriter, r *http.Request) {
	api.listStudents(w, r, false)
}

func (api API) AdmissionRecords(w http.ResponseWriter, r *http.Request) {
	api.listStudents(w, r, true)
}

func (api API) CreateAdmission(w http.ResponseWriter, r *http.Request) {
	api.saveAdmission(w, r, 0)
}

func (api API) listStudents(w http.ResponseWriter, r *http.Request, admissionsOnly bool) {
	filters := r.URL.Query()
	filterValue := func(name string) string {
		value := strings.TrimSpace(filters.Get(name))
		if strings.EqualFold(value, "Select an option") {
			return ""
		}
		return value
	}
	status := filterValue("status")
	if status != "" && !models.ValidAdmissionStatus(status) {
		badRequest(w, "Select a valid admission status")
		return
	}
	classID, ok := optionalID(w, filterValue("class_id"))
	if !ok {
		return
	}
	sectionID, ok := optionalID(w, filterValue("section_id"))
	if !ok {
		return
	}
	section := filterValue("section")
	if section != "" && !models.ValidAdmissionSection(section) {
		badRequest(w, "Select section A, B, or C")
		return
	}
	query := studentAdmissionSummary + studentAdmissionJoins + " WHERE u.role = ?"
	args := []any{models.Student}
	if admissionsOnly {
		query += " AND a.student_id IS NOT NULL"
	}
	if status != "" {
		query += " AND COALESCE(a.admission_status, 'APPROVED') = ?"
		args = append(args, status)
	}
	if classID != 0 {
		query += " AND COALESCE(a.class_id, IF(a.student_id IS NULL, p.class_id, NULL)) = ?"
		args = append(args, classID)
	}
	if sectionID != 0 {
		query += " AND s.id = ?"
		args = append(args, sectionID)
	}
	if section != "" {
		query += " AND s.name = ?"
		args = append(args, section)
	}
	api.list(w, r, query+" ORDER BY u.full_name, u.id", args...)
}

func (api API) StudentAdmission(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if r.Method == http.MethodPut {
		api.saveAdmission(w, r, id)
		return
	}
	records, err := api.queryRecords(r, studentAdmissionSummary+`, DATE_FORMAT(a.date_of_birth, '%Y-%m-%d') AS date_of_birth,
	a.gender, a.blood_group, a.birth_registration_number, COALESCE(a.roll_no, p.roll_no) AS roll_no,
 a.academic_session, a.academic_year, a.academic_group, a.previous_school_name, a.father_name, a.mother_name,
 a.father_mobile, a.mother_mobile, a.guardian_name, a.present_address, a.permanent_address`+
		studentAdmissionJoins+" WHERE u.id = ? AND u.role = ?", id, models.Student)
	if err != nil {
		internalError(w, err)
		return
	}
	if len(records) == 0 {
		middleware.Write(w, http.StatusNotFound, nil, "Student not found")
		return
	}
	middleware.Write(w, http.StatusOK, records[0], "")
}

type admissionInput struct {
	FullName                string  `json:"full_name"`
	RegistrationNumber      string  `json:"registration_number"`
	Password                string  `json:"password"`
	ConfirmPassword         *string `json:"confirm_password"`
	DateOfBirth             string  `json:"date_of_birth"`
	Gender                  string  `json:"gender"`
	BloodGroup              string  `json:"blood_group"`
	BirthRegistrationNumber string  `json:"birth_registration_number"`
	Class                   int     `json:"admission_class"`
	ClassID                 uint64  `json:"class_id"`
	SectionID               uint64  `json:"section_id"`
	RollNo                  string  `json:"roll_no"`
	Session                 string  `json:"academic_session"`
	Year                    int     `json:"academic_year"`
	Group                   string  `json:"academic_group"`
	PreviousSchoolName      string  `json:"previous_school_name"`
	FatherName              string  `json:"father_name"`
	MotherName              string  `json:"mother_name"`
	FatherMobile            string  `json:"father_mobile"`
	MotherMobile            string  `json:"mother_mobile"`
	GuardianName            string  `json:"guardian_name"`
	PresentAddress          string  `json:"present_address"`
	PermanentAddress        string  `json:"permanent_address"`
	Status                  string  `json:"admission_status"`
}

func (in *admissionInput) validate(creating bool) string {
	for _, field := range []struct {
		value    *string
		label    string
		limit    int
		required bool
	}{
		{&in.FullName, "student name", 150, true}, {&in.RegistrationNumber, "registration number", 80, true},
		{&in.FatherName, "father's name", 150, true}, {&in.MotherName, "mother's name", 150, true},
		{&in.Session, "academic session", 40, false}, {&in.RollNo, "roll number", 50, false},
		{&in.BirthRegistrationNumber, "birth registration number", 80, false},
		{&in.PreviousSchoolName, "previous school name", 150, false}, {&in.GuardianName, "guardian name", 150, false},
		{&in.FatherMobile, "father's mobile", 30, false}, {&in.MotherMobile, "mother's mobile", 30, false},
		{&in.PresentAddress, "present address", 500, false}, {&in.PermanentAddress, "permanent address", 500, false},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if (field.required && *field.value == "") || utf8.RuneCountInString(*field.value) > field.limit {
			return "Enter a valid " + field.label
		}
	}
	if date, err := time.Parse(time.DateOnly, in.DateOfBirth); err != nil || date.Year() < 1000 || in.DateOfBirth > schoolDate() {
		return "Enter a valid date of birth"
	}
	if !slices.Contains([]string{"Male", "Female", "Other"}, in.Gender) {
		return "Select a gender"
	}
	if !slices.Contains([]string{"", "A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}, in.BloodGroup) {
		return "Select a valid blood group"
	}
	if in.Class < 1 || in.Class > 10 {
		return "Select an admission class from 1 to 10"
	}
	if in.Class >= 9 {
		in.Group = models.AdmissionGroupCode(in.Group)
		if !models.ValidAcademicGroup(in.Group) {
			return "Select an academic group for Class 9 or 10"
		}
	} else if in.Group != "" {
		return "Academic groups are available only for Class 9 and 10"
	}
	if in.Year != 0 && (in.Year < 1000 || in.Year > 9999) {
		return "Enter a four-digit academic year"
	}
	if in.Session == "" {
		in.Session = models.DefaultAdmissionSession
	}
	if in.Year == 0 {
		in.Year = models.DefaultAdmissionYear
	}
	if creating && in.Status == "" {
		in.Status = models.AdmissionPending
	}
	if creating && in.Status != models.AdmissionPending {
		return "New admissions must start as Pending"
	}
	if !models.ValidAdmissionStatus(in.Status) {
		return "Select an admission status"
	}
	if (creating || in.Password != "") && (len(in.Password) < 8 || len(in.Password) > 72) {
		return "Enter a password of 8–72 bytes"
	}
	if in.ConfirmPassword != nil && in.Password != *in.ConfirmPassword {
		return "Passwords do not match"
	}
	return ""
}

func (api API) saveAdmission(w http.ResponseWriter, r *http.Request, id uint64) {
	creating := id == 0
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		middleware.Write(w, http.StatusUnsupportedMediaType, nil, "Send admission details as application/json")
		return
	}
	var in admissionInput
	if !readJSONLimit(w, r, &in, 24<<10) {
		return
	}
	if in.Class < 0 || in.Class > 10 || (in.Class == 0 && in.ClassID == 0) {
		badRequest(w, "Select an admission class from 1 to 10")
		return
	}
	if in.SectionID == 0 {
		badRequest(w, "Select a section for the admission class")
		return
	}
	ctx := r.Context()
	tx, err := api.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	var classID uint64
	var className, sectionName string
	err = tx.QueryRowContext(ctx, `SELECT c.id, c.name, s.name FROM sections s JOIN classes c ON c.id = s.class_id
 WHERE s.id = ? FOR SHARE`, in.SectionID).Scan(&classID, &className, &sectionName)
	if errors.Is(err, sql.ErrNoRows) {
		badRequest(w, "Select a section for the admission class")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if !models.ValidAdmissionSection(sectionName) {
		badRequest(w, "Select section A, B, or C")
		return
	}
	grade := models.AdmissionGrade(className)
	if (in.ClassID != 0 && in.ClassID != classID) || (in.Class != 0 && in.Class != grade) {
		badRequest(w, "Select a section that belongs to the admission class")
		return
	}
	in.Class = grade
	if message := in.validate(creating); message != "" {
		badRequest(w, message)
		return
	}
	var hash []byte
	if in.Password != "" {
		hash, err = bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			internalError(w, err)
			return
		}
	}
	enroll := in.Status == models.AdmissionApproved
	if enroll {
		// Promotions also lock the current enrollment before writing school records.
		var sameEnrollment bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM student_admissions
 WHERE student_id = ? AND admission_status = ? AND section_id = ? AND roll_no = ?)
 FROM student_profiles WHERE user_id = ? FOR UPDATE`, id, models.AdmissionApproved, in.SectionID, in.RollNo, id).Scan(&sameEnrollment)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			internalError(w, err)
			return
		}
		enroll = !sameEnrollment
	}
	var result sql.Result
	if creating {
		result, err = tx.ExecContext(ctx, `INSERT INTO users (full_name, password_hash, role, registration_number)
 VALUES (?, ?, ?, ?)`, in.FullName, hash, models.Student, in.RegistrationNumber)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE users SET full_name = ?, registration_number = ?,
 password_hash = COALESCE(?, password_hash) WHERE id = ? AND role = ?`, in.FullName, in.RegistrationNumber, hash, id, models.Student)
	}
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 && strings.Contains(duplicate.Message, "unique_registration_number") {
			middleware.Write(w, http.StatusConflict, nil, "Registration number is already in use")
			return
		}
		databaseError(w, err)
		return
	}
	if creating {
		created, err := result.LastInsertId()
		if err != nil {
			internalError(w, err)
			return
		}
		id = uint64(created)
	} else {
		matched, err := result.RowsAffected()
		if err != nil {
			internalError(w, err)
			return
		}
		if matched == 0 {
			middleware.Write(w, http.StatusNotFound, nil, "Student not found")
			return
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO student_admissions (student_id, date_of_birth, gender, blood_group, birth_registration_number,
 admission_class, class_id, section_id, roll_no, academic_session, academic_year, academic_group, previous_school_name, father_name, mother_name,
 father_mobile, mother_mobile, guardian_name, present_address, permanent_address, required_documents, admission_status)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, '', ?) AS incoming
 ON DUPLICATE KEY UPDATE date_of_birth = incoming.date_of_birth, gender = incoming.gender, blood_group = incoming.blood_group,
 birth_registration_number = incoming.birth_registration_number, admission_class = incoming.admission_class, class_id = incoming.class_id, section_id = incoming.section_id,
 roll_no = incoming.roll_no, academic_session = incoming.academic_session, academic_year = incoming.academic_year,
 academic_group = incoming.academic_group, previous_school_name = incoming.previous_school_name, father_name = incoming.father_name,
 mother_name = incoming.mother_name, father_mobile = incoming.father_mobile, mother_mobile = incoming.mother_mobile,
 guardian_name = incoming.guardian_name, present_address = incoming.present_address, permanent_address = incoming.permanent_address,
 admission_status = incoming.admission_status`,
		id, in.DateOfBirth, in.Gender, in.BloodGroup, in.BirthRegistrationNumber, in.Class, classID, in.SectionID, in.RollNo, in.Session, in.Year,
		in.Group, in.PreviousSchoolName, in.FatherName, in.MotherName, in.FatherMobile, in.MotherMobile, in.GuardianName,
		in.PresentAddress, in.PermanentAddress, in.Status)
	if err != nil {
		databaseError(w, err)
		return
	}
	if enroll {
		if err := enrollFromAdmission(ctx, tx, id, classID, in.SectionID, in.RollNo); err != nil {
			databaseError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	status := http.StatusOK
	if creating {
		status = http.StatusCreated
	}
	middleware.Write(w, status, map[string]any{"id": id, "admission_status": in.Status}, "")
}

func enrollFromAdmission(ctx context.Context, tx *sql.Tx, id, classID, sectionID uint64, roll string) error {
	if roll == "" {
		roll = strconv.FormatUint(id, 10)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO student_profiles (user_id, class_id, section_id, roll_no)
 SELECT ?, ?, ?, ? FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM student_promotions WHERE student_id = ?)
 ON DUPLICATE KEY UPDATE class_id = ?, section_id = ?, roll_no = ?`, id, classID, sectionID, roll, id, classID, sectionID, roll)
	return err
}

func (api API) ChangeAdmissionStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var in struct {
		Status string `json:"admission_status"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !models.ValidAdmissionStatus(in.Status) {
		badRequest(w, "Select a valid admission status")
		return
	}
	ctx := r.Context()
	tx, err := api.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	if in.Status == models.AdmissionApproved {
		var profileID uint64
		err = tx.QueryRowContext(ctx, "SELECT id FROM student_profiles WHERE user_id = ? FOR UPDATE", id).Scan(&profileID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			internalError(w, err)
			return
		}
	}
	var userID uint64
	var classID, sectionID uint64
	var oldStatus, roll string
	err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id = ? AND role = ? FOR UPDATE", id, models.Student).Scan(&userID)
	if err == nil {
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(class_id, 0), COALESCE(section_id, 0), admission_status, roll_no
 FROM student_admissions WHERE student_id = ?`, id).Scan(&classID, &sectionID, &oldStatus, &roll)
	}
	if errors.Is(err, sql.ErrNoRows) {
		middleware.Write(w, http.StatusNotFound, nil, "Admission not found")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if oldStatus != in.Status {
		if in.Status == models.AdmissionApproved {
			if classID == 0 || sectionID == 0 {
				badRequest(w, "Set the class and section in Edit admission before approving")
				return
			}
			if err := enrollFromAdmission(ctx, tx, id, classID, sectionID, roll); err != nil {
				databaseError(w, err)
				return
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE student_admissions SET admission_status = ? WHERE student_id = ?", in.Status, id); err != nil {
			databaseError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, map[string]string{"admission_status": in.Status}, "")
}
