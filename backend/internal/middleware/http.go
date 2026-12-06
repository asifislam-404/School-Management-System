package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"school/backend/models"
)

type Claims struct {
	UserID uint64 `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type contextKey struct{}

const AdmissionAccessError = "Only ADMIN can access admissions"

func Write(w http.ResponseWriter, status int, data any, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	var responseError any
	if message != "" {
		responseError = message
	}
	json.NewEncoder(w).Encode(struct {
		Success bool `json:"success"`
		Data    any  `json:"data"`
		Error   any  `json:"error"`
	}{status < 400, data, responseError})
}

func Issue(secret []byte, user models.User) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID: user.ID, Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "school-management", IssuedAt: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func Current(r *http.Request) *Claims {
	claims, _ := r.Context().Value(contextKey{}).(*Claims)
	return claims
}

// ForStudentView scopes an authorized, read-only guardian route to the selected child.
func ForStudentView(r *http.Request, id uint64) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, &Claims{UserID: id, Role: models.Student}))
}

func Authenticate(secret []byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			Write(w, http.StatusUnauthorized, nil, "Bearer token required")
			return
		}
		claims := new(Claims)
		token, err := jwt.ParseWithClaims(parts[1], claims, func(_ *jwt.Token) (any, error) {
			return secret, nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("school-management"), jwt.WithExpirationRequired())
		if err != nil || !token.Valid || claims.UserID == 0 || !models.ValidRole(claims.Role) {
			Write(w, http.StatusUnauthorized, nil, "Invalid or expired token")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, claims)))
	})
}

func RequireRoles(roles ...string) func(http.Handler) http.Handler {
	return RequireRolesWithMessage("Access denied", roles...)
}

func RequireRolesWithMessage(message string, roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := Current(r)
			if claims == nil {
				Write(w, http.StatusUnauthorized, nil, "Authentication required")
				return
			}
			for _, role := range roles {
				if role == claims.Role {
					next.ServeHTTP(w, r)
					return
				}
			}
			Write(w, http.StatusForbidden, nil, message)
		})
	}
}

func RequireActiveStudent(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := Current(r)
		if claims.Role == models.Student {
			var active bool
			err := db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM users u
 LEFT JOIN student_admissions a ON a.student_id = u.id WHERE u.id = ? AND u.role = ?
 AND COALESCE(a.admission_status, ?) = ?)`, claims.UserID, models.Student, models.AdmissionApproved, models.AdmissionApproved).Scan(&active)
			if err != nil {
				log.Printf("Check student account status: %v", err)
				Write(w, http.StatusInternalServerError, nil, "Internal server error")
				return
			}
			if !active {
				Write(w, http.StatusUnauthorized, nil, "Student account is inactive")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func CORS(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if origin != "" && r.Header.Get("Origin") == origin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
