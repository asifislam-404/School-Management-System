package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"school/backend/internal/middleware"
	"school/backend/models"
)

func badRequest(w http.ResponseWriter, message string) {
	middleware.Write(w, http.StatusBadRequest, nil, message)
}

func databaseError(w http.ResponseWriter, err error) {
	var failure *mysql.MySQLError
	if errors.As(err, &failure) {
		switch failure.Number {
		case 1062:
			middleware.Write(w, http.StatusConflict, nil, "This record already exists")
			return
		case 1451:
			middleware.Write(w, http.StatusConflict, nil, "Other records still reference this record")
			return
		case 1452:
			badRequest(w, "Select valid related records")
			return
		}
	}
	internalError(w, err)
}

func readJSON(w http.ResponseWriter, r *http.Request, input any) bool {
	return readJSONLimit(w, r, input, 8192)
}

func readJSONLimit(w http.ResponseWriter, r *http.Request, input any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || decoder.Decode(new(any)) != io.EOF {
		badRequest(w, "Invalid JSON body")
		return false
	}
	return true
}

func validText(value string, limit int) bool {
	return value != "" && utf8.RuneCountInString(value) <= limit
}

func optionalID(w http.ResponseWriter, value string) (uint64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		badRequest(w, "Invalid ID")
		return 0, false
	}
	return id, true
}

func (api API) list(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	records, err := api.queryRecords(r, query, args...)
	if err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, records, "")
}

func (api API) queryRecords(r *http.Request, query string, args ...any) ([]map[string]any, error) {
	rows, err := api.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	records := make([]map[string]any, 0)
	values := make([]any, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		record := make(map[string]any, len(columns))
		for i, column := range columns {
			value := values[i]
			if bytes, ok := value.([]byte); ok {
				value = string(bytes)
			}
			record[column] = value
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

func mutation(w http.ResponseWriter, result sql.Result, err error, method string) {
	if err != nil {
		databaseError(w, err)
		return
	}
	if method == http.MethodPost {
		id, err := result.LastInsertId()
		if err != nil {
			internalError(w, err)
			return
		}
		if id == 0 {
			badRequest(w, "Select an existing teacher or student")
			return
		}
		middleware.Write(w, http.StatusCreated, map[string]int64{"id": id}, "")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if affected == 0 {
		middleware.Write(w, http.StatusNotFound, nil, "Record not found")
		return
	}
	middleware.Write(w, http.StatusOK, map[string]any{}, "")
}

type catalogQueries struct{ list, insert, update, remove string }

var catalogs = map[string]catalogQueries{
	"classes":  {"SELECT id, name, created_at FROM classes ORDER BY name", "INSERT INTO classes (name) VALUES (?)", "UPDATE classes SET name = ? WHERE id = ?", "DELETE FROM classes WHERE id = ?"},
	"sections": {"SELECT id, class_id, name FROM sections WHERE (? = 0 OR class_id = ?) ORDER BY name", "INSERT INTO sections (name, class_id) VALUES (?, ?)", "UPDATE sections SET name = ?, class_id = ? WHERE id = ?", "DELETE FROM sections WHERE id = ?"},
	"subjects": {"SELECT id, name, code FROM subjects ORDER BY name", "INSERT INTO subjects (name, code) VALUES (?, ?)", "UPDATE subjects SET name = ?, code = ? WHERE id = ?", "DELETE FROM subjects WHERE id = ?"},
}

func (api API) Catalog(resource string) http.HandlerFunc {
	queries := catalogs[resource]
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if resource == "sections" {
				classID, ok := optionalID(w, r.URL.Query().Get("class_id"))
				if ok {
					api.list(w, r, queries.list, classID, classID)
				}
			} else {
				api.list(w, r, queries.list)
			}
			return
		}
		id, ok := optionalID(w, r.PathValue("id"))
		if !ok {
			return
		}
		query := queries.remove
		args := []any{id}
		if r.Method != http.MethodDelete {
			var input struct {
				Name    string `json:"name"`
				Code    string `json:"code"`
				ClassID uint64 `json:"class_id"`
			}
			if !readJSON(w, r, &input) {
				return
			}
			input.Name = strings.TrimSpace(input.Name)
			input.Code = strings.TrimSpace(input.Code)
			if !validText(input.Name, 150) || (resource == "subjects" && !validText(input.Code, 50)) || (resource == "sections" && input.ClassID == 0) {
				badRequest(w, "Provide a valid name and required fields")
				return
			}
			args = []any{input.Name}
			switch resource {
			case "sections":
				args = append(args, input.ClassID)
			case "subjects":
				args = append(args, input.Code)
			}
			query = queries.insert
			if r.Method == http.MethodPut {
				query = queries.update
				args = append(args, id)
			}
		}
		result, err := api.DB.ExecContext(r.Context(), query, args...)
		mutation(w, result, err, r.Method)
	}
}

func (api API) Accounts(role string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if role == models.Teacher {
				api.listTeachers(w, r)
				return
			}
			api.list(w, r, "SELECT id, full_name, email, account_id, registration_number, role, created_at FROM users WHERE role = ? ORDER BY full_name", role)
			return
		}
		id, ok := optionalID(w, r.PathValue("id"))
		if !ok {
			return
		}
		ctx := r.Context()
		if r.Method == http.MethodDelete {
			result, err := api.DB.ExecContext(ctx, "DELETE FROM users WHERE id = ? AND role = ?", id, role)
			mutation(w, result, err, r.Method)
			return
		}
		var input struct {
			FullName      string   `json:"full_name"`
			AccountID     string   `json:"account_id"`
			Password      string   `json:"password"`
			MobileNumber  *string  `json:"mobile_number"`
			TeacherStatus *string  `json:"teacher_status"`
			SubjectID     *uint64  `json:"subject_id"`
			SubjectIDs    []uint64 `json:"subject_ids"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		input.FullName = strings.TrimSpace(input.FullName)
		input.AccountID = strings.TrimSpace(input.AccountID)
		creating := r.Method == http.MethodPost
		if !validText(input.AccountID, 80) || !validText(input.FullName, 150) ||
			((creating || input.Password != "") && (len(input.Password) < 8 || len(input.Password) > 72)) {
			badRequest(w, "Provide a name, valid account ID, and password (8–72 bytes for a new password)")
			return
		}
		if role == models.Teacher {
			if input.SubjectIDs == nil && input.SubjectID != nil {
				input.SubjectIDs = []uint64{*input.SubjectID}
			}
			if ((creating || input.SubjectIDs != nil) && len(input.SubjectIDs) == 0) || slices.Contains(input.SubjectIDs, 0) {
				badRequest(w, "Select at least one valid subject for the teacher")
				return
			}
			if input.MobileNumber != nil {
				*input.MobileNumber = strings.TrimSpace(*input.MobileNumber)
			}
			if (creating && (input.MobileNumber == nil || *input.MobileNumber == "")) ||
				(input.MobileNumber != nil && *input.MobileNumber != "" && !validMobileNumber(*input.MobileNumber)) {
				badRequest(w, "Enter a valid teacher mobile number")
				return
			}
			if input.TeacherStatus == nil && creating {
				status := models.TeacherActive
				input.TeacherStatus = &status
			}
			if input.TeacherStatus != nil && !models.ValidTeacherStatus(*input.TeacherStatus) {
				badRequest(w, "Select Active or On Leave for the teacher")
				return
			}
		} else if input.MobileNumber != nil || input.TeacherStatus != nil || input.SubjectID != nil || input.SubjectIDs != nil {
			badRequest(w, "Mobile number, teacher status, and subject are available for teacher accounts")
			return
		}
		var hash []byte
		var err error
		if input.Password != "" {
			hash, err = bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
			if err != nil {
				internalError(w, err)
				return
			}
		}
		exec := api.DB.ExecContext
		var tx *sql.Tx
		if input.SubjectIDs != nil {
			tx, err = api.DB.BeginTx(ctx, nil)
			if err != nil {
				internalError(w, err)
				return
			}
			defer tx.Rollback()
			exec = tx.ExecContext
		}
		if r.Method == http.MethodPut {
			result, err := exec(ctx, `UPDATE users SET full_name = ?, account_id = ?, password_hash = COALESCE(?, password_hash),
 mobile_number = COALESCE(?, mobile_number), teacher_status = COALESCE(?, teacher_status) WHERE id = ? AND role = ?`,
				input.FullName, input.AccountID, hash, input.MobileNumber, input.TeacherStatus, id, role)
			if err == nil && tx != nil {
				matched, countErr := result.RowsAffected()
				if countErr != nil {
					internalError(w, countErr)
					return
				}
				if matched != 0 && !saveTeacherSubjects(w, r, tx, id, input.SubjectIDs) {
					return
				}
			}
			mutation(w, result, err, r.Method)
			return
		}
		result, err := exec(ctx, `INSERT INTO users (full_name, account_id, password_hash, role, mobile_number, teacher_status)
 VALUES (?, ?, ?, ?, ?, ?)`, input.FullName, input.AccountID, hash, role, input.MobileNumber, input.TeacherStatus)
		if err != nil {
			databaseError(w, err)
			return
		}
		created, err := result.LastInsertId()
		if err != nil {
			internalError(w, err)
			return
		}
		if tx != nil && !saveTeacherSubjects(w, r, tx, uint64(created), input.SubjectIDs) {
			return
		}
		middleware.Write(w, http.StatusCreated, map[string]any{"id": created, "full_name": input.FullName, "account_id": input.AccountID, "role": role}, "")
	}
}

func validMobileNumber(value string) bool {
	if len(value) > 30 {
		return false
	}
	digits := 0
	for i, c := range value {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '+' && i == 0, c == ' ', c == '-', c == '(', c == ')':
		default:
			return false
		}
	}
	return digits >= 7 && digits <= 15
}

func (api API) Enrollments(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		api.list(w, r, `SELECT p.id, p.user_id, u.full_name, p.class_id, c.name AS class_name,
   p.section_id, s.name AS section_name, p.roll_no FROM student_profiles p JOIN users u ON u.id = p.user_id
   JOIN classes c ON c.id = p.class_id JOIN sections s ON s.id = p.section_id ORDER BY c.name, s.name, p.roll_no`)
		return
	}
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodDelete {
		result, err := api.DB.ExecContext(ctx, "DELETE FROM student_profiles WHERE id = ?", id)
		mutation(w, result, err, r.Method)
		return
	}
	var input struct {
		UserID    uint64 `json:"user_id"`
		ClassID   uint64 `json:"class_id"`
		SectionID uint64 `json:"section_id"`
		RollNo    string `json:"roll_no"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.RollNo = strings.TrimSpace(input.RollNo)
	if input.ClassID == 0 || input.SectionID == 0 || !validText(input.RollNo, 50) || (r.Method == http.MethodPost && input.UserID == 0) {
		badRequest(w, "Provide valid enrollment fields")
		return
	}
	if r.Method == http.MethodPut {
		result, err := api.DB.ExecContext(ctx, "UPDATE student_profiles SET class_id = ?, section_id = ?, roll_no = ? WHERE id = ?", input.ClassID, input.SectionID, input.RollNo, id)
		mutation(w, result, err, r.Method)
		return
	}
	result, err := api.DB.ExecContext(ctx, `INSERT INTO student_profiles (user_id, class_id, section_id, roll_no)
  SELECT id, ?, ?, ? FROM users WHERE id = ? AND role = ?`, input.ClassID, input.SectionID, input.RollNo, input.UserID, models.Student)
	mutation(w, result, err, r.Method)
}

const allocationList = `SELECT a.id, a.teacher_id, u.full_name AS teacher_name, a.class_id, c.name AS class_name,
 a.section_id, s.name AS section_name, a.subject_id, b.name AS subject_name
 FROM teacher_allocations a JOIN users u ON u.id = a.teacher_id JOIN classes c ON c.id = a.class_id
 JOIN sections s ON s.id = a.section_id JOIN subjects b ON b.id = a.subject_id`

func (api API) Allocations(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		api.list(w, r, allocationList+" ORDER BY a.id")
		return
	}
	var input struct {
		TeacherID uint64 `json:"teacher_id"`
		ClassID   uint64 `json:"class_id"`
		SectionID uint64 `json:"section_id"`
		SubjectID uint64 `json:"subject_id"`
		Group     string `json:"academic_group"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.TeacherID == 0 || input.ClassID == 0 || input.SectionID == 0 || input.SubjectID == 0 {
		badRequest(w, "Select a teacher, class, section, and subject")
		return
	}
	name, ok := api.className(w, r, input.ClassID)
	if !ok {
		return
	}
	grade := models.AdmissionGrade(name)
	if (grade == 9 && !models.ValidAcademicGroup(input.Group)) || (input.Group != "" && (grade < 9 || !models.ValidAcademicGroup(input.Group))) {
		badRequest(w, "Select a valid academic group for the class")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO teacher_allocations (teacher_id, class_id, section_id, subject_id)
 SELECT u.id, ?, ?, ? FROM users u JOIN teacher_subjects ts ON ts.teacher_id = u.id AND ts.subject_id = ?
 WHERE u.id = ? AND u.role = ? AND (
  EXISTS (SELECT 1 FROM class_subjects cs WHERE cs.class_id = ? AND cs.subject_id = ? AND (cs.academic_group IS NULL OR cs.academic_group = ?))
  OR (? AND NOT EXISTS (SELECT 1 FROM class_subjects WHERE class_id = ?)))`,
		input.ClassID, input.SectionID, input.SubjectID, input.SubjectID, input.TeacherID, models.Teacher,
		input.ClassID, input.SubjectID, input.Group, grade == 0 || grade == 10, input.ClassID)
	portalInsert(w, result, err, "Select a subject offered by the class and group and a teacher assigned to that subject")
}

func (api API) TeacherAllocations(w http.ResponseWriter, r *http.Request) {
	api.list(w, r, allocationList+" WHERE a.teacher_id = ? ORDER BY a.id", middleware.Current(r).UserID)
}
