package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"school/backend/internal/middleware"
	"school/backend/models"
)

type API struct {
	DB        *sql.DB
	JWTSecret []byte
}

type credentials struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var input credentials
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		middleware.Write(w, http.StatusBadRequest, nil, "Invalid JSON body")
		return input, false
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.FullName = strings.TrimSpace(input.FullName)
	return input, true
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("API error: %v", err)
	middleware.Write(w, http.StatusInternalServerError, nil, "Internal server error")
}

func (api API) Login(w http.ResponseWriter, r *http.Request) {
	input, ok := readCredentials(w, r)
	if !ok {
		return
	}
	var user models.User
	var hash string
	err := api.DB.QueryRowContext(r.Context(), `SELECT id, full_name, email, role, created_at, password_hash
 FROM users WHERE email = ?`, input.Email).Scan(&user.ID, &user.FullName, &user.Email, &user.Role, &user.CreatedAt, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		internalError(w, err)
		return
	}
	if err != nil || len(input.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil {
		middleware.Write(w, http.StatusUnauthorized, nil, "Invalid email or password")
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
	err := api.DB.QueryRowContext(r.Context(), "SELECT id, full_name, email, role, created_at FROM users WHERE id = ?", claims.UserID).
		Scan(&user.ID, &user.FullName, &user.Email, &user.Role, &user.CreatedAt)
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

func (api API) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	input, ok := readCredentials(w, r)
	if !ok {
		return
	}
	email, err := mail.ParseAddress(input.Email)
	if err != nil || email.Address != input.Email || len(input.Email) > 254 ||
		input.FullName == "" || utf8.RuneCountInString(input.FullName) > 150 ||
		len(input.Password) < 8 || len(input.Password) > 72 {
		middleware.Write(w, http.StatusBadRequest, nil, "Provide a valid name, email, and password (8–72 bytes)")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		internalError(w, err)
		return
	}
	_, err = api.DB.ExecContext(r.Context(), "INSERT INTO users (full_name, email, password_hash, role) VALUES (?, ?, ?, ?)",
		input.FullName, input.Email, hash, models.Admin)
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		middleware.Write(w, http.StatusConflict, nil, "Email is already in use")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusCreated, map[string]string{"full_name": input.FullName, "email": input.Email, "role": models.Admin}, "")
}

func (api API) ListUsers(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	if role != "" && !models.ValidRole(role) {
		middleware.Write(w, http.StatusBadRequest, nil, "Invalid role filter")
		return
	}
	const query = "SELECT id, full_name, email, role, created_at FROM users"
	rows, err := api.DB.QueryContext(r.Context(), query+" WHERE (? = '' OR role = ?) ORDER BY id", role, role)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	users := make([]models.User, 0)
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.FullName, &user.Email, &user.Role, &user.CreatedAt); err != nil {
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
