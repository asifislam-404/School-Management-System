package handlers

import (
	"database/sql"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"school/backend/internal/middleware"
	"school/backend/models"
)

const notesDirectory = "backend/uploads/notes"
const maxPDFSize = 15 << 20

func (api API) UploadNote(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPDFSize+(64<<10))
	if err := r.ParseMultipartForm(maxPDFSize); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			middleware.Write(w, http.StatusRequestEntityTooLarge, nil, "PDF files must be at most 15 MB")
		} else {
			badRequest(w, "Invalid multipart form")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	allocationID, ok := optionalID(w, r.FormValue("allocation_id"))
	if !ok {
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if allocationID == 0 || !validText(title, 200) {
		badRequest(w, "Provide an allocation and a title")
		return
	}
	teacherID := middleware.Current(r).UserID
	ctx := r.Context()
	var allowed bool
	err := api.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM teacher_allocations WHERE id = ? AND teacher_id = ?)", allocationID, teacherID).Scan(&allowed)
	if err != nil {
		internalError(w, err)
		return
	}
	if !allowed {
		middleware.Write(w, http.StatusForbidden, nil, "Allocation is not assigned to you")
		return
	}
	source, header, err := r.FormFile("file")
	if err != nil {
		badRequest(w, "Select a PDF file")
		return
	}
	defer source.Close()
	if header.Size > maxPDFSize {
		middleware.Write(w, http.StatusRequestEntityTooLarge, nil, "PDF files must be at most 15 MB")
		return
	}
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	var sniff [512]byte
	size, err := io.ReadFull(source, sniff[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		internalError(w, err)
		return
	}
	if !validText(name, 255) || !strings.EqualFold(filepath.Ext(name), ".pdf") || http.DetectContentType(sniff[:size]) != "application/pdf" {
		badRequest(w, "Only PDF files are accepted")
		return
	}
	if _, err = source.Seek(0, io.SeekStart); err != nil {
		internalError(w, err)
		return
	}
	if err = os.MkdirAll(notesDirectory, 0700); err != nil {
		internalError(w, err)
		return
	}
	destination, err := os.CreateTemp(notesDirectory, "note-"+strconv.FormatInt(time.Now().UnixMilli(), 10)+"-*.pdf")
	if err != nil {
		internalError(w, err)
		return
	}
	saved := false
	defer func() {
		if !saved {
			os.Remove(destination.Name())
		}
	}()
	_, copyError := io.Copy(destination, source)
	closeError := destination.Close()
	if err := errors.Join(copyError, closeError); err != nil {
		internalError(w, err)
		return
	}
	result, err := api.DB.ExecContext(ctx, "INSERT INTO class_notes (allocation_id, title, file_name, file_path, uploaded_by) VALUES (?, ?, ?, ?, ?)",
		allocationID, title, name, filepath.Base(destination.Name()), teacherID)
	if err == nil {
		saved = true
	}
	mutation(w, result, err, http.MethodPost)
}

const noteAccess = ` FROM class_notes n JOIN teacher_allocations a ON a.id = n.allocation_id
 JOIN classes c ON c.id = a.class_id JOIN sections s ON s.id = a.section_id
 JOIN subjects b ON b.id = a.subject_id
 WHERE (? IN ('ADMIN', 'SUPER_ADMIN')
 OR (? = 'TEACHER' AND n.uploaded_by = ? AND a.teacher_id = ?)
 OR (? = 'STUDENT' AND EXISTS (
  SELECT 1 FROM student_profiles p WHERE p.user_id = ? AND p.class_id = a.class_id AND p.section_id = a.section_id
 )))`

func noteAccessArgs(r *http.Request) []any {
	claims := middleware.Current(r)
	return []any{claims.Role, claims.Role, claims.UserID, claims.UserID, claims.Role, claims.UserID}
}

func (api API) Notes(w http.ResponseWriter, r *http.Request) {
	var filter string
	var value string
	switch middleware.Current(r).Role {
	case models.Teacher:
		filter = " AND (? = 0 OR a.id = ?)"
		value = r.URL.Query().Get("allocation_id")
	case models.Student:
		filter = " AND (? = 0 OR b.id = ?)"
		value = r.URL.Query().Get("subject_id")
	}
	args := noteAccessArgs(r)
	if filter != "" {
		id, ok := optionalID(w, value)
		if !ok {
			return
		}
		args = append(args, id, id)
	}
	api.list(w, r, `SELECT n.id, n.allocation_id, n.title, n.file_name, n.created_at,
  c.name AS class_name, s.name AS section_name, b.id AS subject_id, b.name AS subject_name`+
		noteAccess+filter+" ORDER BY n.created_at DESC, n.id DESC", args...)
}

func (api API) DownloadNote(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var name, path string
	err := api.DB.QueryRowContext(r.Context(), "SELECT n.file_name, n.file_path"+noteAccess+" AND n.id = ?", append(noteAccessArgs(r), id)...).Scan(&name, &path)
	if errors.Is(err, sql.ErrNoRows) {
		middleware.Write(w, http.StatusNotFound, nil, "Note not found")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if !strings.HasPrefix(path, "note-") || filepath.Base(path) != path || filepath.Ext(path) != ".pdf" {
		middleware.Write(w, http.StatusNotFound, nil, "File not found")
		return
	}
	file, err := os.Open(filepath.Join(notesDirectory, path))
	if errors.Is(err, os.ErrNotExist) {
		middleware.Write(w, http.StatusNotFound, nil, "File not found")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
