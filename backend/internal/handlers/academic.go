package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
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
	rows, err := api.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		internalError(w, err)
		return
	}
	records := make([]map[string]any, 0)
	values := make([]any, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			internalError(w, err)
			return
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
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, records, "")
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
			api.list(w, r, "SELECT id, full_name, email, role, created_at FROM users WHERE role = ? ORDER BY full_name", role)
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
			credentials
			ClassID   uint64 `json:"class_id"`
			SectionID uint64 `json:"section_id"`
			RollNo    string `json:"roll_no"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		input.FullName = strings.TrimSpace(input.FullName)
		input.Email = strings.ToLower(strings.TrimSpace(input.Email))
		input.RollNo = strings.TrimSpace(input.RollNo)
		address, err := mail.ParseAddress(input.Email)
		hasEnrollment := input.ClassID != 0 || input.SectionID != 0 || input.RollNo != ""
		if err != nil || address.Address != input.Email || len(input.Email) > 254 || !validText(input.FullName, 150) ||
			((r.Method == http.MethodPost || input.Password != "") && (len(input.Password) < 8 || len(input.Password) > 72)) ||
			(hasEnrollment && (r.Method != http.MethodPost || role != models.Student || input.ClassID == 0 || input.SectionID == 0 || !validText(input.RollNo, 50))) {
			badRequest(w, "Provide valid account and enrollment fields")
			return
		}
		var hash []byte
		if input.Password != "" {
			hash, err = bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
			if err != nil {
				internalError(w, err)
				return
			}
		}
		if r.Method == http.MethodPut {
			result, err := api.DB.ExecContext(ctx, "UPDATE users SET full_name = ?, email = ?, password_hash = COALESCE(?, password_hash) WHERE id = ? AND role = ?", input.FullName, input.Email, hash, id, role)
			mutation(w, result, err, r.Method)
			return
		}
		tx, err := api.DB.BeginTx(ctx, nil)
		if err != nil {
			internalError(w, err)
			return
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, "INSERT INTO users (full_name, email, password_hash, role) VALUES (?, ?, ?, ?)", input.FullName, input.Email, hash, role)
		if err != nil {
			databaseError(w, err)
			return
		}
		if hasEnrollment {
			userID, err := result.LastInsertId()
			if err != nil {
				internalError(w, err)
				return
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO student_profiles (user_id, class_id, section_id, roll_no) VALUES (?, ?, ?, ?)", userID, input.ClassID, input.SectionID, input.RollNo); err != nil {
				databaseError(w, err)
				return
			}
		}
		if err = tx.Commit(); err != nil {
			internalError(w, err)
			return
		}
		mutation(w, result, nil, r.Method)
	}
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
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.TeacherID == 0 || input.ClassID == 0 || input.SectionID == 0 || input.SubjectID == 0 {
		badRequest(w, "Select a teacher, class, section, and subject")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO teacher_allocations (teacher_id, class_id, section_id, subject_id)
  SELECT id, ?, ?, ? FROM users WHERE id = ? AND role = ?`, input.ClassID, input.SectionID, input.SubjectID, input.TeacherID, models.Teacher)
	mutation(w, result, err, r.Method)
}

func (api API) TeacherAllocations(w http.ResponseWriter, r *http.Request) {
	api.list(w, r, allocationList+" WHERE a.teacher_id = ? ORDER BY a.id", middleware.Current(r).UserID)
}
