package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"school/backend/internal/middleware"
	"school/backend/models"
)

type operation struct{ Method, Path, Fields string }

const admissionFields = "full_name date_of_birth gender blood_group birth_registration_number class_id section_id roll_no academic_session academic_year academic_group previous_school_name father_name mother_name father_mobile mother_mobile guardian_name present_address permanent_address registration_number password confirm_password admission_status"

var operations = map[string]operation{
	"class":                {"POST", "classes", "name"},
	"section":              {"POST", "sections", "name #class_id"},
	"subject":              {"POST", "subjects", "name code"},
	"delete-class":         {"DELETE", "classes/{id}", ""},
	"delete-section":       {"DELETE", "sections/{id}", ""},
	"delete-subject":       {"DELETE", "subjects/{id}", ""},
	"teacher":              {"POST", "teachers", "full_name account_id mobile_number subject_ids password"},
	"edit-teacher":         {"PUT", "teachers/{id}", "full_name account_id mobile_number subject_ids teacher_status password"},
	"admission":            {"POST", "admin/students/admission", admissionFields},
	"edit-admission":       {"PUT", admissionRecordsPath + "/{id}", admissionFields},
	"admission-status":     {"PATCH", admissionRecordsPath + "/{id}/status", "admission_status"},
	"admin":                {"POST", "admin/sub-admins", "full_name account_id password"},
	"guardian":             {"POST", "guardians", "full_name account_id password"},
	"guardian-link":        {"POST", "guardian-links", "#guardian_id #student_id"},
	"guardian-unlink":      {"DELETE", "guardian-links", "#guardian_id #student_id"},
	"allocation":           {"POST", "allocations", "#teacher_id #class_id #section_id #subject_id academic_group"},
	"class-subject":        {"POST", "admin/class-subjects", "#class_id #subject_id academic_group"},
	"delete-class-subject": {"DELETE", "admin/class-subjects/{id}", ""},
	"routine":              {"POST", "routine", "#allocation_id #weekday starts_at ends_at"},
	"delete-routine":       {"DELETE", "routine/{id}", ""},
	"notice":               {"POST", "notices", "#class_id ?section_id title message"},
	"delete-notice":        {"DELETE", "notices/{id}", ""},
	"homework":             {"POST", "homework", "#allocation_id title instructions due_at"},
	"feedback":             {"PUT", "homework/submissions/{id}/feedback", "feedback"},
	"marks":                {"POST", "report-marks", "#allocation_id #student_id term #score #max_score"},
	"year":                 {"POST", "academic-years", "name starts_on ends_on"},
	"promotion":            {"POST", "promotions", "#student_id #from_year_id #to_year_id #class_id #section_id roll_no"},
	"fee":                  {"POST", "fees", "#student_id title due_date $amount"},
	"cash":                 {"POST", "receipts", "#invoice_id $amount request_key"},
	"password":             {"PUT", "student/password", "current_password new_password"},
	"assessment":           {"POST", "assessments", "#allocation_id title"},
	"answers":              {"POST", "assessments/{id}", ""},
	"written":              {"PUT", "submissions/{id}/grade", "#written_score"},
	"start":                {"POST", "attendance-sessions", "#allocation_id"},
	"close":                {"PUT", "attendance-sessions/{id}/close", ""},
	"correct":              {"PUT", "attendance-sessions/{id}/mark", "#student_id status reason"},
	"upload-note":          {"POST", "notes", ""},
	"upload-homework":      {"POST", "homework/{id}/submit", ""},
}

func positiveID(value string) bool {
	id, err := strconv.ParseUint(value, 10, 64)
	return err == nil && id != 0
}

func amount(value string) (int64, error) {
	major, minor, _ := strings.Cut(strings.TrimSpace(value), ".")
	if major == "" || len(minor) > 2 {
		return 0, fmt.Errorf("enter a valid amount in BDT")
	}
	a, err := strconv.ParseUint(major, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("enter a valid amount in BDT")
	}
	b, err := strconv.ParseUint(minor+strings.Repeat("0", 2-len(minor)), 10, 8)
	if err != nil {
		return 0, fmt.Errorf("enter a valid amount with up to two decimals")
	}
	return int64(a*100 + b), nil
}

func randomKey() string {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return ""
	}
	s := hex.EncodeToString(data[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func (ui UI) submit(w http.ResponseWriter, r *http.Request) {
	user, err := ui.user(r)
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	action := r.PathValue("action")
	op, ok := operations[action]
	if !ok {
		http.NotFound(w, r)
		return
	}
	admissionAction := action == "admission" || action == "edit-admission" || action == "admission-status"
	if admissionAction && user.Role != models.Admin {
		middleware.Write(w, http.StatusForbidden, nil, middleware.AdmissionAccessError)
		return
	}
	size := int64(128 << 10)
	if action == "upload-note" {
		size = 16 << 20
	}
	if action == "upload-homework" {
		size = 5 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, size)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if admissionAction {
			middleware.Write(w, http.StatusUnsupportedMediaType, nil, "Admissions does not accept file uploads")
			return
		}
		err = r.ParseMultipartForm(256 << 10)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		http.Error(w, "Form is too large or invalid", 400)
		return
	}
	if !ui.csrfOK(r, r.FormValue("_csrf")) {
		http.Error(w, "Access denied", 403)
		return
	}
	view := r.FormValue("_view")
	path := op.Path
	id := r.FormValue("id")
	if strings.Contains(path, "{id}") {
		if !positiveID(id) {
			http.Error(w, "Invalid record", 400)
			return
		}
		path = strings.ReplaceAll(path, "{id}", id)
	}
	err = ui.applyForm(r, action, op, "/api/"+path)
	if err != nil {
		if (action == "teacher" || action == "edit-teacher") && isAdmin(user.Role) {
			p := page{User: user, CSRF: ui.csrf(r), View: "accounts", Error: err.Error()}
			(screen{ui, r, &p}).admin()
			ui.render(w, http.StatusBadRequest, p)
			return
		}
		if admissionAction {
			p := page{User: user, CSRF: ui.csrf(r), View: "admissions", Error: err.Error()}
			(screen{ui, r, &p}).admin()
			ui.render(w, http.StatusBadRequest, p)
			return
		}
		back := dashboardURL(view)
		if context := r.FormValue("_detail"); positiveID(context) {
			back = dashboardURL(view, "id", context)
		}
		ui.render(w, 400, page{User: user, CSRF: ui.csrf(r), Title: "Could not save", View: view, Error: err.Error(), Nav: []link{{"Back to dashboard", back}}})
		return
	}
	query := url.Values{"view": {view}, "saved": {"1"}}
	if classID := r.FormValue("_class_id"); (action == "class-subject" || action == "delete-class-subject") && positiveID(classID) {
		query.Set("class_id", classID)
	}
	if admissionAction {
		query.Set("view", "admissions")
		if action != "admission" {
			for name, values := range admissionFilters(r) {
				query[name] = values
			}
		}
	}
	if context := r.FormValue("_detail"); positiveID(context) {
		query.Set("id", context)
	}
	if action == "start" && positiveID(r.FormValue("allocation_id")) {
		query.Set("allocation_id", r.FormValue("allocation_id"))
	}
	http.Redirect(w, r, "/dashboard?"+query.Encode(), http.StatusSeeOther)
}

func (ui UI) applyForm(r *http.Request, action string, op operation, path string) error {
	if action == "admission" || action == "edit-admission" {
		return ui.submitAdmission(r, op, path)
	}
	if action == "upload-note" || action == "upload-homework" {
		return ui.upload(r, path)
	}
	data := map[string]any{}
	for _, raw := range strings.Fields(op.Fields) {
		if raw == "subject_ids" {
			ids := make([]uint64, 0, len(r.PostForm[raw]))
			for _, value := range r.PostForm[raw] {
				id, err := strconv.ParseUint(value, 10, 64)
				if err != nil || id == 0 {
					return fmt.Errorf("select valid subjects for the teacher")
				}
				ids = append(ids, id)
			}
			data[raw] = ids
			continue
		}
		key := strings.TrimLeft(raw, "#?$")
		value := r.FormValue(key)
		switch raw[0] {
		case '#', '?':
			if value == "" && raw[0] == '?' {
				data[key] = nil
				continue
			}
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return fmt.Errorf("provide a valid %s", strings.ReplaceAll(key, "_", " "))
			}
			data[key] = n
		case '$':
			n, err := amount(value)
			if err != nil {
				return err
			}
			data[key] = n
		default:
			data[key] = value
		}
	}
	switch action {
	case "class-subject":
		data["is_optional"] = r.PostForm.Get("is_optional") == "true"
	case "assessment":
		questions, err := parseQuestions(r)
		if err != nil {
			return err
		}
		data["questions"] = questions
	case "answers":
		var questions []record
		if err := ui.call(r, http.MethodGet, path, nil, &questions); err != nil {
			return err
		}
		answers := make([]record, len(questions))
		for i, q := range questions {
			answer := r.FormValue("answer_" + strconv.Itoa(i))
			if choices, ok := q["options"].([]any); ok && len(choices) > 0 {
				value, err := strconv.Atoi(answer)
				if err != nil {
					return fmt.Errorf("select an answer for question %d", i+1)
				}
				answers[i] = record{"choice": value}
			} else {
				answers[i] = record{"text": answer}
			}
		}
		data["answers"] = answers
	case "password":
		if r.FormValue("new_password") != r.FormValue("confirm_password") {
			return fmt.Errorf("new passwords do not match")
		}
	case "cash":
		if data["request_key"] == "" {
			return fmt.Errorf("reload the payment form")
		}
	case "correct":
		if strings.TrimSpace(r.FormValue("reason")) == "" {
			return fmt.Errorf("enter a correction reason")
		}
	}
	return ui.call(r, op.Method, path, data, nil)
}

func (ui UI) submitAdmission(r *http.Request, op operation, path string) error {
	session := r.PostForm.Get("academic_session")
	year := r.PostForm.Get("academic_year")
	if year == "" {
		var err error
		session, year, err = manualAdmissionYear(session)
		if err != nil {
			return err
		}
	}
	payload := make(map[string]any)
	for _, name := range strings.Fields(op.Fields) {
		if r.PostForm.Has(name) {
			payload[name] = r.PostForm.Get(name)
		}
	}
	payload["academic_session"] = session
	for name, value := range map[string]string{"class_id": r.PostForm.Get("class_id"), "section_id": r.PostForm.Get("section_id"), "academic_year": year} {
		id, err := strconv.ParseUint(value, 10, 64)
		if err != nil || id == 0 {
			return fmt.Errorf("provide a valid %s", strings.ReplaceAll(name, "_", " "))
		}
		payload[name] = id
	}
	return ui.call(r, op.Method, path, payload, nil)
}

func manualAdmissionYear(session string) (string, string, error) {
	session = strings.TrimSpace(session)
	if session == "" {
		session = models.DefaultAdmissionSession
	}
	start, end, hasRange := strings.Cut(strings.ReplaceAll(session, "–", "-"), "-")
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	startYear, err := strconv.Atoi(start)
	if err == nil && len(start) == 4 && startYear >= 1000 {
		if !hasRange {
			return start, start, nil
		}
		endYear, err := strconv.Atoi(end)
		if err == nil && len(end) == 4 && endYear == startYear+1 {
			return start + "–" + end, end, nil
		}
	}
	return "", "", fmt.Errorf("enter an academic year like 2026–2027")
}

func parseQuestions(r *http.Request) ([]record, error) {
	var questions []record
	for i := 0; i < 30; i++ {
		n := strconv.Itoa(i)
		prompt := strings.TrimSpace(r.FormValue("prompt_" + n))
		if prompt == "" {
			continue
		}
		points, err := strconv.Atoi(r.FormValue("points_" + n))
		if err != nil {
			return nil, fmt.Errorf("enter points for question %d", i+1)
		}
		q := record{"prompt": prompt, "points": points}
		if r.FormValue("type_"+n) == "mcq" {
			var options []string
			correct, err := strconv.Atoi(r.FormValue("correct_" + n))
			if err != nil {
				return nil, fmt.Errorf("select the correct option for question %d", i+1)
			}
			chosen := -1
			for j := 0; j < 4; j++ {
				text := strings.TrimSpace(r.FormValue("option_" + n + "_" + strconv.Itoa(j)))
				if text == "" {
					continue
				}
				if j == correct {
					chosen = len(options)
				}
				options = append(options, text)
			}
			if chosen < 0 {
				return nil, fmt.Errorf("enter the text of the correct option for question %d", i+1)
			}
			q["options"] = options
			q["correct"] = chosen
		}
		questions = append(questions, q)
	}
	return questions, nil
}

func (ui UI) upload(r *http.Request, path string) error {
	file, header, err := r.FormFile("file")
	if err != nil {
		return fmt.Errorf("choose a file")
	}
	defer file.Close()
	var body bytes.Buffer
	multipart := multipart.NewWriter(&body)
	for _, name := range []string{"title", "allocation_id"} {
		if value := r.FormValue(name); value != "" {
			if err := multipart.WriteField(name, value); err != nil {
				return err
			}
		}
	}
	out, err := multipart.CreateFormFile("file", header.Filename)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, file); err != nil {
		return err
	}
	if err = multipart.Close(); err != nil {
		return err
	}
	return ui.callRequest(ui.request(r, http.MethodPost, path, multipart.FormDataContentType(), &body), nil)
}

func (ui UI) download(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !positiveID(id) {
		http.NotFound(w, r)
		return
	}
	var path string
	switch r.URL.Query().Get("kind") {
	case "note":
		path = "/api/notes/" + id + "/download"
	case "homework":
		path = "/api/homework-files/" + id
	default:
		http.NotFound(w, r)
		return
	}
	ui.api.ServeHTTP(w, ui.request(r, http.MethodGet, path, "", nil))
}

func (ui UI) face(w http.ResponseWriter, r *http.Request) {
	if token(r) == "" {
		http.Error(w, "Sign in first", 401)
		return
	}
	if r.Method != http.MethodGet && !ui.csrfOK(r, r.Header.Get("X-CSRF-Token")) {
		http.Error(w, "Access denied", 403)
		return
	}
	id := r.URL.Query().Get("id")
	var path string
	switch {
	case r.PathValue("operation") == "enroll" && r.Method == http.MethodPost:
		path = "/api/face-profiles"
	case r.PathValue("operation") == "roster" && r.Method == http.MethodGet && positiveID(id):
		path = "/api/attendance-sessions/" + id + "/roster"
	case r.PathValue("operation") == "mark" && r.Method == http.MethodPut && positiveID(id):
		path = "/api/attendance-sessions/" + id + "/mark"
	default:
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	ui.api.ServeHTTP(w, ui.request(r, r.Method, path, "application/json", r.Body))
}
