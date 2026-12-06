package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"school/backend/internal/middleware"
	"school/backend/models"
)

type API struct {
	DB        *sql.DB
	JWTSecret []byte
}

const userColumns = `u.id, u.full_name, COALESCE(u.email, ''), COALESCE(u.account_id, ''),
 COALESCE(u.registration_number, ''), u.role, u.created_at`

func internalError(w http.ResponseWriter, err error) {
	log.Printf("API error: %v", err)
	middleware.Write(w, http.StatusInternalServerError, nil, "Internal server error")
}

func (api API) Login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AdminID               string `json:"admin_id"`
		RegistrationNumber    string `json:"registration_number"`
		TeacherRegistrationID string `json:"teacher_registration_id"`
		GuardianID            string `json:"guardian_id"`
		Password              string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	var identifier, predicate string
	for _, choice := range []struct{ value, predicate string }{
		{input.AdminID, "u.account_id = ? AND u.role IN ('ADMIN', 'SUPER_ADMIN')"},
		{input.RegistrationNumber, "u.registration_number = ? AND u.role = 'STUDENT'"},
		{input.TeacherRegistrationID, "u.account_id = ? AND u.role = 'TEACHER'"},
		{input.GuardianID, "u.account_id = ? AND u.role = 'GUARDIAN'"},
	} {
		if value := strings.TrimSpace(choice.value); value != "" {
			if identifier != "" {
				badRequest(w, "Provide one account identifier")
				return
			}
			identifier, predicate = value, choice.predicate
		}
	}
	if !validText(identifier, 80) || input.Password == "" || len(input.Password) > 72 {
		badRequest(w, "Provide a valid account identifier and password")
		return
	}
	var user models.User
	var hash, admissionStatus string
	err := api.DB.QueryRowContext(r.Context(), `SELECT `+userColumns+`, u.password_hash, COALESCE(a.admission_status, ?) FROM users u
 LEFT JOIN student_admissions a ON a.student_id = u.id WHERE `+predicate, models.AdmissionApproved, identifier).
		Scan(&user.ID, &user.FullName, &user.Email, &user.AccountID, &user.RegistrationNumber, &user.Role, &user.CreatedAt, &hash, &admissionStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		internalError(w, err)
		return
	}
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil {
		middleware.Write(w, http.StatusUnauthorized, nil, "Invalid credentials")
		return
	}
	if user.Role == models.Student && admissionStatus != models.AdmissionApproved {
		middleware.Write(w, http.StatusForbidden, nil, "Student account is inactive until admission is approved")
		return
	}
	token, err := middleware.Issue(api.JWTSecret, user)
	if err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, map[string]any{"token": token, "user": user}, "")
}

func (api API) Me(w http.ResponseWriter, r *http.Request) {
	var user models.User
	claims := middleware.Current(r)
	err := api.DB.QueryRowContext(r.Context(), "SELECT "+userColumns+" FROM users u WHERE u.id = ?", claims.UserID).
		Scan(&user.ID, &user.FullName, &user.Email, &user.AccountID, &user.RegistrationNumber, &user.Role, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && user.Role != claims.Role) {
		middleware.Write(w, http.StatusUnauthorized, nil, "Session is no longer valid")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, user, "")
}

func (api API) ListUsers(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	if role != "" && !models.ValidRole(role) {
		middleware.Write(w, http.StatusBadRequest, nil, "Invalid role filter")
		return
	}
	rows, err := api.DB.QueryContext(r.Context(), "SELECT "+userColumns+" FROM users u WHERE (? = '' OR u.role = ?) ORDER BY u.id", role, role)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	users := make([]models.User, 0)
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.FullName, &user.Email, &user.AccountID, &user.RegistrationNumber, &user.Role, &user.CreatedAt); err != nil {
			internalError(w, err)
			return
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, users, "")
}
