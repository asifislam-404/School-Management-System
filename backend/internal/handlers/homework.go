package handlers

import (
	"database/sql"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"school/backend/internal/middleware"
	"school/backend/models"
)

func schoolTime() time.Time {
	return time.Now().In(time.FixedZone("Dhaka", 6*60*60))
}

func (api API) Homework(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		const fields = `SELECT h.id,h.title,h.instructions,DATE_FORMAT(h.due_at,'%Y-%m-%dT%H:%i') AS due_at,b.name AS subject,c.name AS class_name,d.name AS section_name`
		const joins = ` JOIN homework h ON h.allocation_id=a.id JOIN subjects b ON b.id=a.subject_id JOIN classes c ON c.id=a.class_id JOIN sections d ON d.id=a.section_id`
		if claims.Role == models.Teacher {
			api.list(w, r, fields+" FROM teacher_allocations a"+joins+" WHERE a.teacher_id=? ORDER BY h.due_at", claims.UserID)
		} else {
			api.list(w, r, fields+`,s.id AS submission_id,s.file_name,s.feedback`+allocationRoster+joins+
				" LEFT JOIN homework_submissions s ON s.homework_id=h.id AND s.student_id=p.user_id WHERE p.user_id=? ORDER BY h.due_at", claims.UserID)
		}
		return
	}
	var in struct {
		Allocation   uint64 `json:"allocation_id"`
		Title        string `json:"title"`
		Instructions string `json:"instructions"`
		Due          string `json:"due_at"`
	}
	if !readJSONLimit(w, r, &in, 32768) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Instructions = strings.TrimSpace(in.Instructions)
	due, err := time.ParseInLocation("2006-01-02T15:04", in.Due, schoolTime().Location())
	if err != nil || !due.After(schoolTime()) || !validText(in.Title, 150) || !validText(in.Instructions, 4000) {
		badRequest(w, "Provide a title, instructions, and a future deadline")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO homework (allocation_id,title,instructions,due_at)
 SELECT id,?,?,? FROM teacher_allocations WHERE id=? AND teacher_id=?`, in.Title, in.Instructions, due.Format(time.DateTime), in.Allocation, claims.UserID)
	portalInsert(w, result, err, "Allocation is unavailable")
}

func portalInsert(w http.ResponseWriter, result sql.Result, err error, message string) {
	if err != nil {
		databaseError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if count == 0 {
		badRequest(w, message)
		return
	}
	mutation(w, result, nil, http.MethodPost)
}

func (api API) SubmitHomework(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	const maxSize = 4 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+(64<<10))
	if err := r.ParseMultipartForm(maxSize); err != nil {
		badRequest(w, "Upload one file of up to 4 MiB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["file"]
	if len(files) != 1 || files[0].Size == 0 || files[0].Size > maxSize {
		badRequest(w, "Upload one file of up to 4 MiB")
		return
	}
	name := filepath.Base(strings.ReplaceAll(files[0].Filename, "\\", "/"))
	if !validText(name, 255) {
		badRequest(w, "Invalid filename")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		internalError(w, err)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		internalError(w, err)
		return
	}
	if len(data) > maxSize {
		badRequest(w, "File exceeds 4 MiB")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO homework_submissions (homework_id,student_id,file_name,file_content)
 SELECT h.id,p.user_id,?,?`+allocationRoster+` JOIN homework h ON h.allocation_id=a.id
 WHERE h.id=? AND p.user_id=? AND h.due_at>=?`, name, data, id, middleware.Current(r).UserID, schoolTime().Format(time.DateTime))
	portalInsert(w, result, err, "Homework is unavailable or the deadline has passed")
}

const homeworkReview = ` FROM homework_submissions s JOIN homework h ON h.id=s.homework_id
 JOIN teacher_allocations a ON a.id=h.allocation_id`

func (api API) HomeworkReview(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	teacher := middleware.Current(r).UserID
	if r.Method == http.MethodGet {
		api.list(w, r, `SELECT s.id,u.full_name,s.file_name,s.submitted_at,s.feedback`+homeworkReview+
			" JOIN users u ON u.id=s.student_id WHERE h.id=? AND a.teacher_id=? ORDER BY s.id", id, teacher)
		return
	}
	var in struct {
		Feedback string `json:"feedback"`
	}
	if !readJSONLimit(w, r, &in, 32768) {
		return
	}
	in.Feedback = strings.TrimSpace(in.Feedback)
	if !validText(in.Feedback, 4000) {
		badRequest(w, "Enter feedback of up to 4000 characters")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `UPDATE homework_submissions s JOIN homework h ON h.id=s.homework_id
 JOIN teacher_allocations a ON a.id=h.allocation_id SET s.feedback=? WHERE s.id=? AND a.teacher_id=?`, in.Feedback, id, teacher)
	mutation(w, result, err, r.Method)
}

func (api API) HomeworkFile(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	claims := middleware.Current(r)
	var name string
	var data []byte
	err := api.DB.QueryRowContext(r.Context(), "SELECT s.file_name,s.file_content"+homeworkReview+
		" WHERE s.id=? AND ((?='STUDENT' AND s.student_id=?) OR (?='TEACHER' AND a.teacher_id=?))",
		id, claims.Role, claims.UserID, claims.Role, claims.UserID).Scan(&name, &data)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Write(data)
}

func (api API) ReportMarks(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		q := `SELECT m.id,m.allocation_id,m.student_id,m.term,m.score,m.max_score,b.name AS subject,
  u.full_name,c.name AS class_name,s.name AS section_name
  FROM report_marks m JOIN teacher_allocations a ON a.id=m.allocation_id JOIN subjects b ON b.id=a.subject_id
  JOIN users u ON u.id=m.student_id JOIN classes c ON c.id=a.class_id JOIN sections s ON s.id=a.section_id`
		filter := "m.student_id"
		if claims.Role == models.Teacher {
			filter = "a.teacher_id"
		}
		api.list(w, r, q+" WHERE "+filter+"=? ORDER BY m.term,b.name", claims.UserID)
		return
	}
	var in struct {
		Allocation uint64 `json:"allocation_id"`
		Student    uint64 `json:"student_id"`
		Term       string `json:"term"`
		Score      *int   `json:"score"`
		Max        int    `json:"max_score"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Term = strings.TrimSpace(in.Term)
	if !validText(in.Term, 80) || in.Score == nil || *in.Score < 0 || in.Max < 1 || in.Max > 1000 || *in.Score > in.Max {
		badRequest(w, "Provide a term and a score within the maximum")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO report_marks (allocation_id,student_id,term,score,max_score)
 SELECT a.id,p.user_id,?,?,?`+allocationRoster+` WHERE a.id=? AND a.teacher_id=? AND p.user_id=?
 ON DUPLICATE KEY UPDATE score=?,max_score=?`, in.Term, *in.Score, in.Max, in.Allocation, claims.UserID, in.Student, *in.Score, in.Max)
	if err != nil {
		databaseError(w, err)
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if changed == 0 {
		badRequest(w, "Select a student in your allocation")
		return
	}
	middleware.Write(w, http.StatusOK, map[string]any{}, "")
}

func (api API) PortalRoster(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	api.list(w, r, "SELECT p.user_id AS id,u.full_name,p.roll_no"+allocationRoster+
		" JOIN users u ON u.id=p.user_id WHERE a.id=? AND a.teacher_id=? ORDER BY p.roll_no", id, middleware.Current(r).UserID)
}
