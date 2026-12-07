package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	expectedEmbeddingDim = 128
	consentTextVersion   = "tkni-biometric-v1"
)

var biometricKeyMu sync.Mutex

// loadBiometricKey loads a 32-byte AES-256 key from BIOMETRIC_ENCRYPTION_KEY.
// In non-production environments, if the env var is unset, it generates and persists
// a random 32-byte key in the local gitignored data directory (never hardcoded in source).
func loadBiometricKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("BIOMETRIC_ENCRYPTION_KEY"))
	if raw != "" {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
		if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
		return nil, errors.New("BIOMETRIC_ENCRYPTION_KEY must be a 32-byte hex (64 chars) or base64 string")
	}

	if strings.EqualFold(getEnv("APP_ENV", "development"), "production") {
		return nil, errors.New("BIOMETRIC_ENCRYPTION_KEY environment variable is required in production")
	}

	biometricKeyMu.Lock()
	defer biometricKeyMu.Unlock()

	dir := biometricDataDir
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dir, ".biometric.key")
	if data, err := os.ReadFile(keyPath); err == nil {
		if b, err := hex.DecodeString(strings.TrimSpace(string(data))); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func validateEmbedding(vec []float64) error {
	if len(vec) != expectedEmbeddingDim {
		return fmt.Errorf("face embedding must contain %d dimensions", expectedEmbeddingDim)
	}
	var sumSq float64
	for _, v := range vec {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 100 {
			return errors.New("face embedding contains invalid numeric values")
		}
		sumSq += v * v
	}
	if math.Sqrt(sumSq) < 0.05 {
		return errors.New("face embedding vector norm is too small")
	}
	return nil
}

func encryptEmbedding(vec []float64) (string, error) {
	if err := validateEmbedding(vec); err != nil {
		return "", err
	}
	key, err := loadBiometricKey()
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(vec)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return "v1:" + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptEmbedding(encoded string) ([]float64, error) {
	if !strings.HasPrefix(encoded, "v1:") {
		return nil, errors.New("unsupported biometric template format")
	}
	key, err := loadBiometricKey()
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, "v1:"))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("corrupted biometric template")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("failed to decrypt biometric template")
	}
	var vec []float64
	if err := json.Unmarshal(plain, &vec); err != nil {
		return nil, err
	}
	if err := validateEmbedding(vec); err != nil {
		return nil, err
	}
	return vec, nil
}

func compareEmbeddings(a, b []float64) (distance float64, cosineSim float64) {
	if len(a) != len(b) || len(a) == 0 {
		return math.MaxFloat64, 0
	}
	var sumSq, dot, normA, normB float64
	for i := range a {
		d := a[i] - b[i]
		sumSq += d * d
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	distance = math.Sqrt(sumSq)
	if normA > 0 && normB > 0 {
		cosineSim = dot / (math.Sqrt(normA) * math.Sqrt(normB))
	}
	return distance, cosineSim
}

func settingFloat(key string, fallback float64) float64 {
	var val string
	if db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&val) == nil {
		if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil && f > 0 {
			return f
		}
	}
	return fallback
}

func settingInt(key string, fallback int) int {
	var val string
	if db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&val) == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func biometricMatchThreshold() float64 {
	if env := strings.TrimSpace(os.Getenv("BIOMETRIC_MATCH_THRESHOLD")); env != "" {
		if f, err := strconv.ParseFloat(env, 64); err == nil && f > 0 {
			return f
		}
	}
	return settingFloat("biometric_match_threshold", 0.55)
}

func biometricRetentionDays() int {
	if env := strings.TrimSpace(os.Getenv("BIOMETRIC_RETENTION_DAYS")); env != "" {
		if n, err := strconv.Atoi(env); err == nil && n > 0 {
			return n
		}
	}
	return settingInt("biometric_retention_days", 365)
}

func biometricMaxRetries() int {
	return settingInt("biometric_max_retries", 5)
}

func isStudentUnderage(dob string) bool {
	dob = strings.TrimSpace(dob)
	if dob == "" {
		return false
	}
	parsed, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return false
	}
	now := time.Now()
	age := now.Year() - parsed.Year()
	if now.YearDay() < parsed.YearDay() {
		age--
	}
	return age < 18
}

// ===================== Rate Limiting & Retry Tracking =====================

type biometricLimiter struct {
	mu           sync.Mutex
	attempts     map[int][]time.Time // student_id -> recent verification timestamps
	sessionFails map[string]int      // "sessionID:studentID" -> failed count
}

var bioLimiter = &biometricLimiter{
	attempts:     map[int][]time.Time{},
	sessionFails: map[string]int{},
}

func (l *biometricLimiter) allowAttempt(studentID int, maxPerMinute int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-1 * time.Minute)
	recent := l.attempts[studentID][:0]
	for _, ts := range l.attempts[studentID] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	if len(recent) >= maxPerMinute {
		l.attempts[studentID] = recent
		return false
	}
	recent = append(recent, now)
	l.attempts[studentID] = recent
	return true
}

func (l *biometricLimiter) failCount(sessionID, studentID int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sessionFails[fmt.Sprintf("%d:%d", sessionID, studentID)]
}

func (l *biometricLimiter) recordFailure(sessionID, studentID int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := fmt.Sprintf("%d:%d", sessionID, studentID)
	l.sessionFails[k]++
	return l.sessionFails[k]
}

func (l *biometricLimiter) resetFailures(sessionID, studentID int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.sessionFails, fmt.Sprintf("%d:%d", sessionID, studentID))
}

func resetBiometricRateLimits() {
	bioLimiter.mu.Lock()
	defer bioLimiter.mu.Unlock()
	bioLimiter.attempts = map[int][]time.Time{}
	bioLimiter.sessionFails = map[string]int{}
}

// ===================== Student Face Registration & Privacy APIs =====================

type StudentFaceStatusDTO struct {
	StudentID              int    `json:"student_id"`
	StudentRoll            string `json:"student_roll"`
	Registered             bool   `json:"registered"`
	ConsentStatus          string `json:"consent_status"`
	ConsentGivenAt         string `json:"consent_given_at,omitempty"`
	ConsentWithdrawnAt     string `json:"consent_withdrawn_at,omitempty"`
	RegistrationDate       string `json:"registration_date,omitempty"`
	UpdatedAt              string `json:"updated_at,omitempty"`
	RetentionExpiresAt     string `json:"retention_expires_at,omitempty"`
	BiometricEnabled       bool   `json:"biometric_enabled"`
	PendingDeletionRequest bool   `json:"pending_deletion_request"`
}

func loadStudentFaceStatus(s Student) StudentFaceStatusDTO {
	out := StudentFaceStatusDTO{
		StudentID:        s.ID,
		StudentRoll:      s.Roll,
		ConsentStatus:    "NONE",
		BiometricEnabled: settingEnabled("biometric_attendance_enabled", "1"),
	}

	var hasTpl, isActive int
	err := db.QueryRow(`SELECT CASE WHEN encrypted_face_template != '' THEN 1 ELSE 0 END,
		is_active, consent_status, consent_given_at, consent_withdrawn_at,
		retention_expires_at, registration_date, updated_at
		FROM student_face_profiles WHERE student_id = ?`, s.ID).
		Scan(&hasTpl, &isActive, &out.ConsentStatus, &out.ConsentGivenAt, &out.ConsentWithdrawnAt,
			&out.RetentionExpiresAt, &out.RegistrationDate, &out.UpdatedAt)
	if err == nil {
		out.Registered = hasTpl == 1 && isActive == 1 && out.ConsentStatus == "GRANTED"
	}

	var delCount int
	db.QueryRow("SELECT COUNT(*) FROM biometric_deletion_requests WHERE student_id = ? AND status = 'PENDING'", s.ID).Scan(&delCount)
	out.PendingDeletionRequest = delCount > 0
	return out
}

func studentFaceStatus(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	sendJSON(w, 200, loadStudentFaceStatus(s))
}

func studentFaceRegister(w http.ResponseWriter, r *http.Request) {
	saveStudentFaceProfile(w, r, false)
}

func studentFaceUpdate(w http.ResponseWriter, r *http.Request) {
	saveStudentFaceProfile(w, r, true)
}

func saveStudentFaceProfile(w http.ResponseWriter, r *http.Request, allowUpdate bool) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	if !settingEnabled("biometric_attendance_enabled", "1") {
		sendError(w, 403, "Biometric face attendance is currently disabled by Admin. Please use manual teacher attendance.")
		return
	}

	var f struct {
		Embedding       []float64 `json:"embedding"`
		ConsentAccepted bool      `json:"consent_accepted"`
		Update          bool      `json:"update"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request payload")
		return
	}
	if !f.ConsentAccepted {
		sendError(w, 400, "Informed biometric consent is required before registering your face")
		return
	}

	encrypted, err := encryptEmbedding(f.Embedding)
	if err != nil {
		sendError(w, 400, "Invalid biometric template: "+err.Error())
		return
	}

	retentionDays := biometricRetentionDays()
	expiresAt := time.Now().UTC().AddDate(0, 0, retentionDays).Format("2006-01-02 15:04:05")

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var alreadyActive int
	tx.QueryRow(`SELECT COUNT(*) FROM student_face_profiles
		WHERE student_id = ? AND is_active = 1 AND consent_status = 'GRANTED' AND encrypted_face_template != ''`, s.ID).Scan(&alreadyActive)
	if alreadyActive > 0 && !allowUpdate && !f.Update {
		sendError(w, 409, "Face is already registered for your account. Use Update My Face or delete your existing face profile first.")
		return
	}

	_, err = tx.Exec(`INSERT INTO student_face_profiles (
			student_id, encrypted_face_template, template_version, embedding_dim,
			consent_status, consent_text_version, consent_given_at, consent_withdrawn_at,
			is_underage, guardian_consent, guardian_name, guardian_relation, guardian_consent_at,
			retention_expires_at, is_active, registration_date, updated_at
		) VALUES (?, ?, 'faceapi-128d-v1', ?, 'GRANTED', ?, datetime('now'), '', 0, 0, '', '', '', ?, 1, datetime('now'), datetime('now'))
		ON CONFLICT (student_id) DO UPDATE SET
			encrypted_face_template = excluded.encrypted_face_template,
			template_version = excluded.template_version,
			embedding_dim = excluded.embedding_dim,
			consent_status = 'GRANTED',
			consent_text_version = excluded.consent_text_version,
			consent_given_at = datetime('now'),
			consent_withdrawn_at = '',
			is_underage = 0,
			guardian_consent = 0,
			guardian_name = '',
			guardian_relation = '',
			guardian_consent_at = '',
			retention_expires_at = excluded.retention_expires_at,
			is_active = 1,
			updated_at = datetime('now')`,
		s.ID, encrypted, expectedEmbeddingDim, consentTextVersion, expiresAt)
	if err != nil {
		sendError(w, 500, "Failed to save face profile")
		return
	}

	action := "FACE_REGISTERED"
	msg := "Face Registration Successful!"
	if alreadyActive > 0 {
		action = "FACE_UPDATED"
		msg = "Face Profile Updated Successfully!"
	}
	insertAuditLogTx(tx, "STUDENT", s.ID, s.Roll, action, "student_face_profile", s.ID,
		"Biometric face template encrypted and saved for authenticated student")

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}

	sendJSON(w, 200, map[string]any{
		"message": msg,
		"status":  loadStudentFaceStatus(s),
	})
}

func studentFaceDelete(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec("DELETE FROM student_face_profiles WHERE student_id = ?", s.ID)
	if err != nil {
		sendError(w, 500, "Failed to delete face profile")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "No registered face profile found to delete")
		return
	}
	tx.Exec("DELETE FROM biometric_deletion_requests WHERE student_id = ? AND status = 'PENDING'", s.ID)
	insertAuditLogTx(tx, "STUDENT", s.ID, s.Roll, "FACE_DELETED_BY_STUDENT", "student_face_profile", s.ID,
		"Student permanently deleted their registered biometric face profile")

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{
		"message": "Registered face data deleted successfully",
		"status":  loadStudentFaceStatus(s),
	})
}

func studentFaceWithdrawConsent(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE student_face_profiles SET
		encrypted_face_template = '',
		consent_status = 'WITHDRAWN',
		consent_withdrawn_at = datetime('now'),
		is_active = 0,
		updated_at = datetime('now')
		WHERE student_id = ?`, s.ID)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "No face profile found to withdraw consent")
		return
	}
	insertAuditLogTx(tx, "STUDENT", s.ID, s.Roll, "FACE_CONSENT_WITHDRAWN", "student_face_profile", s.ID,
		"Student withdrew biometric consent; encrypted template wiped")

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{
		"message": "Biometric consent withdrawn and template removed",
		"status":  loadStudentFaceStatus(s),
	})
}

func studentFaceDeletionRequest(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	var f struct {
		Reason string `json:"reason"`
	}
	_ = readJSON(r, &f)
	f.Reason = strings.TrimSpace(f.Reason)

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	// Immediately wipe stored template and deactivate profile on deletion request.
	tx.Exec(`UPDATE student_face_profiles SET
		encrypted_face_template = '',
		consent_status = 'PENDING_DELETE',
		consent_withdrawn_at = datetime('now'),
		is_active = 0,
		updated_at = datetime('now')
		WHERE student_id = ?`, s.ID)

	var pending int
	tx.QueryRow("SELECT COUNT(*) FROM biometric_deletion_requests WHERE student_id = ? AND status = 'PENDING'", s.ID).Scan(&pending)
	if pending == 0 {
		if _, err := tx.Exec(`INSERT INTO biometric_deletion_requests (student_id, reason, status) VALUES (?, ?, 'PENDING')`,
			s.ID, f.Reason); err != nil {
			sendError(w, 500, "Failed to submit deletion request")
			return
		}
	}

	insertAuditLogTx(tx, "STUDENT", s.ID, s.Roll, "FACE_DELETION_REQUESTED", "student_face_profile", s.ID,
		"Biometric data deletion requested; template immediately deactivated and wiped")

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{
		"message": "Biometric data deletion request submitted and active template cleared",
		"status":  loadStudentFaceStatus(s),
	})
}

// ===================== Admin Biometric & Audit Management =====================

func adminFaceAttendanceOverview(w http.ResponseWriter, r *http.Request) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))

	// 1. Settings
	settings := map[string]any{
		"biometric_attendance_enabled": settingEnabled("biometric_attendance_enabled", "1"),
		"biometric_retention_days":     biometricRetentionDays(),
		"biometric_match_threshold":    biometricMatchThreshold(),
		"biometric_max_retries":        biometricMaxRetries(),
	}

	// 2. Attendance sessions
	sWhere := []string{"1=1"}
	sArgs := []any{}
	if sesID > 0 {
		sWhere, sArgs = append(sWhere, "ats.academic_session_id = ?"), append(sArgs, sesID)
	}
	if cid > 0 {
		sWhere, sArgs = append(sWhere, "ats.class_id = ?"), append(sArgs, cid)
	}
	if sid > 0 {
		sWhere, sArgs = append(sWhere, "ats.section_id = ?"), append(sArgs, sid)
	}
	expireOverdueAttendanceSessions()

	sessionsList := []AttendanceSessionDTO{}
	sRows, err := db.Query(`SELECT ats.id, ats.session_code, ats.teacher_id, COALESCE(t.name, '-'),
		ats.class_id, c.name, ats.section_id, sec.name,
		COALESCE(ats.subject_id, 0), COALESCE(sub.name, 'Daily Section Attendance'),
		ats.academic_session_id, ses.name, ats.attendance_date, ats.start_time, ats.end_time, ats.expires_at, ats.status,
		(SELECT COUNT(*) FROM student_class_assignments sca WHERE sca.academic_session_id = ats.academic_session_id AND sca.class_id = ats.class_id AND sca.section_id = ats.section_id),
		(SELECT COUNT(*) FROM attendance a WHERE (a.attendance_session_id = ats.id OR (a.academic_session_id = ats.academic_session_id AND a.class_id = ats.class_id AND a.section_id = ats.section_id AND a.attendance_date = ats.attendance_date AND COALESCE(a.subject_id, 0) = COALESCE(ats.subject_id, 0))) AND a.status = 'Present'),
		(SELECT COUNT(*) FROM attendance a WHERE (a.attendance_session_id = ats.id OR (a.academic_session_id = ats.academic_session_id AND a.class_id = ats.class_id AND a.section_id = ats.section_id AND a.attendance_date = ats.attendance_date AND COALESCE(a.subject_id, 0) = COALESCE(ats.subject_id, 0))) AND a.status = 'Absent'),
		(SELECT COUNT(*) FROM attendance a WHERE (a.attendance_session_id = ats.id OR (a.academic_session_id = ats.academic_session_id AND a.class_id = ats.class_id AND a.section_id = ats.section_id AND a.attendance_date = ats.attendance_date AND COALESCE(a.subject_id, 0) = COALESCE(ats.subject_id, 0))) AND a.status = 'Late'),
		(SELECT COUNT(*) FROM attendance a WHERE (a.attendance_session_id = ats.id OR (a.academic_session_id = ats.academic_session_id AND a.class_id = ats.class_id AND a.section_id = ats.section_id AND a.attendance_date = ats.attendance_date AND COALESCE(a.subject_id, 0) = COALESCE(ats.subject_id, 0))) AND a.status = 'Leave')
		FROM attendance_sessions ats
		JOIN classes c ON c.id = ats.class_id
		JOIN sections sec ON sec.id = ats.section_id
		JOIN academic_sessions ses ON ses.id = ats.academic_session_id
		LEFT JOIN teachers t ON t.id = ats.teacher_id
		LEFT JOIN subjects sub ON sub.id = ats.subject_id
		WHERE `+strings.Join(sWhere, " AND ")+`
		ORDER BY ats.id DESC LIMIT 100`, sArgs...)
	if err == nil {
		for sRows.Next() {
			var dto AttendanceSessionDTO
			sRows.Scan(&dto.ID, &dto.SessionCode, &dto.TeacherID, &dto.TeacherName,
				&dto.ClassID, &dto.ClassName, &dto.SectionID, &dto.SectionName,
				&dto.SubjectID, &dto.SubjectName, &dto.AcademicSessionID, &dto.SessionName,
				&dto.AttendanceDate, &dto.StartTime, &dto.EndTime, &dto.ExpiresAt, &dto.Status,
				&dto.TotalStudents, &dto.PresentCount, &dto.AbsentCount, &dto.LateCount, &dto.LeaveCount)
			marked := dto.PresentCount + dto.AbsentCount + dto.LateCount + dto.LeaveCount
			dto.PendingCount = max(0, dto.TotalStudents-marked)
			sessionsList = append(sessionsList, dto)
		}
		sRows.Close()
	}

	// 3. Biometric registration & consent status (NEVER expose encrypted_face_template!)
	type profileView struct {
		StudentID          int    `json:"student_id"`
		Roll               string `json:"roll"`
		Name               string `json:"name"`
		ClassName          string `json:"class_name"`
		SectionName        string `json:"section_name"`
		Registered         bool   `json:"registered"`
		ConsentStatus      string `json:"consent_status"`
		RegistrationDate   string `json:"registration_date"`
		RetentionExpiresAt string `json:"retention_expires_at"`
	}
	pWhere := []string{"sca.academic_session_id = ?"}
	pArgs := []any{sesID}
	if cid > 0 {
		pWhere, pArgs = append(pWhere, "sca.class_id = ?"), append(pArgs, cid)
	}
	if sid > 0 {
		pWhere, pArgs = append(pWhere, "sca.section_id = ?"), append(pArgs, sid)
	}
	profiles := []profileView{}
	pRows, err := db.Query(`SELECT st.id, st.roll, st.name, c.name, sec.name,
		CASE WHEN sfp.id IS NOT NULL AND sfp.encrypted_face_template != '' AND sfp.is_active = 1 AND sfp.consent_status = 'GRANTED' THEN 1 ELSE 0 END,
		COALESCE(sfp.consent_status, 'NOT_REGISTERED'),
		COALESCE(sfp.registration_date, ''), COALESCE(sfp.retention_expires_at, '')
		FROM student_class_assignments sca
		JOIN students st ON st.id = sca.student_id
		JOIN classes c ON c.id = sca.class_id
		JOIN sections sec ON sec.id = sca.section_id
		LEFT JOIN student_face_profiles sfp ON sfp.student_id = st.id
		WHERE `+strings.Join(pWhere, " AND ")+`
		ORDER BY c.code, sec.code, sca.class_roll`, pArgs...)
	if err == nil {
		for pRows.Next() {
			var pv profileView
			var reg int
			pRows.Scan(&pv.StudentID, &pv.Roll, &pv.Name, &pv.ClassName, &pv.SectionName,
				&reg, &pv.ConsentStatus, &pv.RegistrationDate, &pv.RetentionExpiresAt)
			pv.Registered = reg == 1
			profiles = append(profiles, pv)
		}
		pRows.Close()
	}

	// 4. Deletion requests
	type delReqView struct {
		ID          int    `json:"id"`
		StudentID   int    `json:"student_id"`
		Roll        string `json:"roll"`
		StudentName string `json:"student_name"`
		Reason      string `json:"reason"`
		Status      string `json:"status"`
		RequestedAt string `json:"requested_at"`
		ProcessedAt string `json:"processed_at"`
		AdminNotes  string `json:"admin_notes"`
	}
	delRequests := []delReqView{}
	dRows, err := db.Query(`SELECT bdr.id, bdr.student_id, st.roll, st.name, bdr.reason, bdr.status, bdr.requested_at, bdr.processed_at, bdr.admin_notes
		FROM biometric_deletion_requests bdr
		JOIN students st ON st.id = bdr.student_id
		ORDER BY CASE WHEN bdr.status = 'PENDING' THEN 0 ELSE 1 END, bdr.id DESC LIMIT 100`)
	if err == nil {
		for dRows.Next() {
			var dr delReqView
			dRows.Scan(&dr.ID, &dr.StudentID, &dr.Roll, &dr.StudentName, &dr.Reason, &dr.Status, &dr.RequestedAt, &dr.ProcessedAt, &dr.AdminNotes)
			delRequests = append(delRequests, dr)
		}
		dRows.Close()
	}

	// 5. Attendance corrections & recent audit logs
	corrections := queryAttendanceCorrections(50)
	logs := queryAuditLogs(50)

	sendJSON(w, 200, map[string]any{
		"settings":          settings,
		"sessions":          sessionsList,
		"profiles":          profiles,
		"deletion_requests": delRequests,
		"corrections":       corrections,
		"audit_logs":        logs,
	})
}

func adminSaveBiometricSettings(w http.ResponseWriter, r *http.Request) {
	var f struct {
		BiometricAttendanceEnabled *bool    `json:"biometric_attendance_enabled"`
		BiometricRetentionDays     *int     `json:"biometric_retention_days"`
		BiometricMatchThreshold    *float64 `json:"biometric_match_threshold"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	if f.BiometricAttendanceEnabled != nil {
		val := "0"
		if *f.BiometricAttendanceEnabled {
			val = "1"
		}
		db.Exec(`INSERT INTO settings (key, value) VALUES ('biometric_attendance_enabled', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, val)
	}
	if f.BiometricRetentionDays != nil {
		if *f.BiometricRetentionDays < 1 || *f.BiometricRetentionDays > 3650 {
			sendError(w, 400, "Retention days must be between 1 and 3650")
			return
		}
		db.Exec(`INSERT INTO settings (key, value) VALUES ('biometric_retention_days', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, strconv.Itoa(*f.BiometricRetentionDays))
	}
	if f.BiometricMatchThreshold != nil {
		if *f.BiometricMatchThreshold < 0.2 || *f.BiometricMatchThreshold > 1.2 {
			sendError(w, 400, "Match threshold must be between 0.20 and 1.20")
			return
		}
		db.Exec(`INSERT INTO settings (key, value) VALUES ('biometric_match_threshold', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, fmt.Sprintf("%.2f", *f.BiometricMatchThreshold))
	}
	insertAuditLog("ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "BIOMETRIC_SETTINGS_UPDATED", "settings", 0, "Updated biometric policy settings")
	sendJSON(w, 200, map[string]any{
		"biometric_attendance_enabled": settingEnabled("biometric_attendance_enabled", "1"),
		"biometric_retention_days":     biometricRetentionDays(),
		"biometric_match_threshold":    biometricMatchThreshold(),
	})
}

func adminProcessDeletionRequest(w http.ResponseWriter, r *http.Request) {
	reqID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || reqID <= 0 {
		sendError(w, 400, "Invalid deletion request ID")
		return
	}
	var f struct {
		Action string `json:"action"` // APPROVE or REJECT
		Notes  string `json:"notes"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	f.Action = strings.ToUpper(strings.TrimSpace(f.Action))
	if f.Action != "APPROVE" && f.Action != "REJECT" {
		sendError(w, 400, "Action must be APPROVE or REJECT")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var studentID int
	var curStatus string
	if err := tx.QueryRow("SELECT student_id, status FROM biometric_deletion_requests WHERE id = ?", reqID).Scan(&studentID, &curStatus); err != nil {
		sendError(w, 404, "Deletion request not found")
		return
	}
	if curStatus != "PENDING" {
		sendError(w, 409, "Deletion request has already been processed")
		return
	}

	newStatus := "COMPLETED"
	if f.Action == "APPROVE" {
		tx.Exec("DELETE FROM student_face_profiles WHERE student_id = ?", studentID)
		insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "FACE_DELETED", "student_face_profile", studentID,
			"Approved biometric deletion request and purged profile")
	} else {
		newStatus = "REJECTED"
		insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "FACE_DELETION_REJECTED", "biometric_deletion_request", reqID,
			"Rejected deletion request (notes: "+strings.TrimSpace(f.Notes)+")")
	}

	tx.Exec(`UPDATE biometric_deletion_requests SET status = ?, processed_at = datetime('now'), admin_notes = ? WHERE id = ?`,
		newStatus, strings.TrimSpace(f.Notes), reqID)

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "status": newStatus})
}

func adminPurgeExpiredBiometrics(w http.ResponseWriter, r *http.Request) {
	res, err := db.Exec(`DELETE FROM student_face_profiles WHERE retention_expires_at != '' AND retention_expires_at < datetime('now')`)
	if err != nil {
		sendError(w, 500, "Failed to purge expired biometric templates")
		return
	}
	n, _ := res.RowsAffected()
	insertAuditLog("ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "BIOMETRIC_RETENTION_PURGE", "student_face_profiles", 0,
		fmt.Sprintf("Purged %d expired biometric profiles", n))
	sendJSON(w, 200, map[string]any{"ok": true, "purged": n})
}

type AuditLogDTO struct {
	ID         int    `json:"id"`
	ActorRole  string `json:"actor_role"`
	ActorID    int    `json:"actor_id"`
	ActorLabel string `json:"actor_label"`
	Action     string `json:"action"`
	EntityType string `json:"entity_type"`
	EntityID   int    `json:"entity_id"`
	Details    string `json:"details"`
	CreatedAt  string `json:"created_at"`
}

func queryAuditLogs(limit int) []AuditLogDTO {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.Query(`SELECT id, actor_role, actor_id, actor_label, action, entity_type, entity_id, details, created_at
		FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return []AuditLogDTO{}
	}
	defer rows.Close()
	list := []AuditLogDTO{}
	for rows.Next() {
		var a AuditLogDTO
		rows.Scan(&a.ID, &a.ActorRole, &a.ActorID, &a.ActorLabel, &a.Action, &a.EntityType, &a.EntityID, &a.Details, &a.CreatedAt)
		list = append(list, a)
	}
	return list
}

func queryAttendanceCorrections(limit int) []AuditLogDTO {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := db.Query(`SELECT id, actor_role, actor_id, actor_label, action, entity_type, entity_id, details, created_at
		FROM audit_logs
		WHERE action IN ('ADMIN_ATTENDANCE_SAVED', 'TEACHER_ATTENDANCE_UPDATED', 'MANUAL_ATTENDANCE_VERIFIED', 'ADMIN_MANUAL_ATTENDANCE_VERIFIED')
		ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return []AuditLogDTO{}
	}
	defer rows.Close()
	list := []AuditLogDTO{}
	for rows.Next() {
		var a AuditLogDTO
		rows.Scan(&a.ID, &a.ActorRole, &a.ActorID, &a.ActorLabel, &a.Action, &a.EntityType, &a.EntityID, &a.Details, &a.CreatedAt)
		list = append(list, a)
	}
	return list
}

func adminListAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("category")), "attendance_corrections") {
		sendJSON(w, 200, queryAttendanceCorrections(limit))
		return
	}
	sendJSON(w, 200, queryAuditLogs(limit))
}
