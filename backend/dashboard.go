package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"school/backend/models"
	"school/frontend"
)

type record map[string]any

type option struct{ Value, Label string }
type field struct {
	Name, Label, Type, Value string
	Accept                   string
	Options                  []option
	Selected                 map[string]bool
	Optional                 bool
	Disabled                 bool
}
type form struct {
	Action, Label, Method string
	Fields                []field
	Groups                []fieldGroup
	Disabled              bool
	Multipart             bool
}
type fieldGroup struct {
	Label  string
	Fields []field
}
type link struct{ Label, URL string }
type row struct {
	Cells  []string
	Status string
	Links  []link
	Forms  []form
}
type section struct {
	ID                 string
	Title, Text        string
	EmptyText          string
	Headings           []string
	Rows               []row
	Forms              []form
	Links              []link
	Camera, Enrollment bool
	CameraID           string
	CameraChoices      []option
}
type page struct {
	User                              models.User
	CSRF, Title, View, Error, Message string
	Nav                               []link
	Sections                          []section
	Login                             bool
	LoginOptions                      []loginOption
	LoginChoice                       *loginOption
	LoginIdentifier                   string
}

type loginOption struct{ Key, Label, Field, FieldLabel string }

var loginOptions = []loginOption{
	{"admin", "Admin Panel", "admin_id", "Admin ID"},
	{"student", "Student Account", "registration_number", "Registration Number"},
	{"teacher", "Teacher Account", "teacher_registration_id", "Teacher Registration ID"},
}

var guardianLogin = loginOption{"guardian", "Guardian Account", "guardian_id", "Guardian ID"}

func findLoginOption(key string) *loginOption {
	for _, option := range loginOptions {
		if option.Key == key {
			return &option
		}
	}
	return nil
}

func signInPage(choice *loginOption) page {
	p := page{Title: "School Management", Login: true, LoginChoice: choice}
	if choice == nil || choice.Key != guardianLogin.Key {
		p.LoginOptions = loginOptions
	}
	return p
}

type UI struct {
	api      http.Handler
	secret   []byte
	template *template.Template
}

const cookieName = "school_session"

func registerDashboard(mux *http.ServeMux, secret []byte) {
	ui := UI{api: mux, secret: secret, template: template.Must(template.New("index.html").Funcs(template.FuncMap{"formData": func(p page, f form) any {
		return struct {
			Page page
			Form form
		}{p, f}
	}}).ParseFS(frontend.Files, "*.html"))}
	mux.HandleFunc("GET /{$}", ui.home)
	mux.HandleFunc("GET /index.html", ui.home)
	mux.HandleFunc("GET /login.html", ui.home)
	mux.HandleFunc("GET /guardian.html", ui.home)
	mux.HandleFunc("POST /login", ui.login)
	mux.HandleFunc("GET /dashboard", ui.dashboard)
	for _, path := range []string{"/student.html", "/teacher.html", "/admin.html"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/dashboard", http.StatusSeeOther) })
	}
	mux.HandleFunc("POST /logout", ui.logout)
	mux.HandleFunc("POST /form/{action}", ui.submit)
	mux.HandleFunc("GET /download", ui.download)
	mux.HandleFunc("GET /export", ui.export)
	mux.HandleFunc("/face/{operation}", ui.face)
}

func token(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (ui UI) csrf(r *http.Request) string {
	mac := hmac.New(sha256.New, ui.secret)
	io.WriteString(mac, "dashboard-form:"+token(r))
	return hex.EncodeToString(mac.Sum(nil))
}

func (ui UI) csrfOK(r *http.Request, supplied string) bool {
	return token(r) != "" && hmac.Equal([]byte(ui.csrf(r)), []byte(supplied))
}

func setSession(w http.ResponseWriter, r *http.Request, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (ui UI) request(r *http.Request, method, path, contentType string, body io.Reader) *http.Request {
	req := httptest.NewRequestWithContext(r.Context(), method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if value := token(r); value != "" {
		req.Header.Set("Authorization", "Bearer "+value)
	}
	return req
}

func (ui UI) call(r *http.Request, method, path string, body any, output any) error {
	var data io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		data = bytes.NewReader(raw)
	}
	return ui.callRequest(ui.request(r, method, path, "application/json", data), output)
}

func (ui UI) callRequest(r *http.Request, output any) error {
	response := httptest.NewRecorder()
	ui.api.ServeHTTP(response, r)
	var envelope struct {
		Success bool
		Error   string
		Data    json.RawMessage
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		return fmt.Errorf("request failed (HTTP %d)", response.Code)
	}
	if !envelope.Success {
		if envelope.Error == "" {
			return fmt.Errorf("request failed (HTTP %d)", response.Code)
		}
		return fmt.Errorf("%s", envelope.Error)
	}
	if output != nil {
		decoder := json.NewDecoder(bytes.NewReader(envelope.Data))
		decoder.UseNumber()
		return decoder.Decode(output)
	}
	return nil
}

func (ui UI) user(r *http.Request) (models.User, error) {
	var user models.User
	err := ui.call(r, http.MethodGet, "/api/auth/me", nil, &user)
	return user, err
}

func (ui UI) render(w http.ResponseWriter, status int, p page) {
	var output bytes.Buffer
	if err := ui.template.ExecuteTemplate(&output, "index.html", p); err != nil {
		http.Error(w, "Unable to render the page", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	output.WriteTo(w)
}

func (ui UI) home(w http.ResponseWriter, r *http.Request) {
	if token(r) != "" {
		if _, err := ui.user(r); err == nil {
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
	}
	choice := findLoginOption(r.URL.Query().Get("account"))
	if r.URL.Path == "/guardian.html" {
		choice = &guardianLogin
	} else if choice == nil && r.URL.Query().Get("student") == "1" {
		choice = findLoginOption("student")
	}
	ui.render(w, http.StatusOK, signInPage(choice))
}

func (ui UI) login(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(parsed.Host, r.Host) || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			http.Error(w, "Access denied", http.StatusForbidden)
			return
		}
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "Access denied", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", 400)
		return
	}
	key := r.PostForm.Get("account")
	choice := findLoginOption(key)
	if key == guardianLogin.Key {
		choice = &guardianLogin
	}
	if choice == nil {
		p := signInPage(nil)
		p.Error = "Select an account to sign in"
		ui.render(w, http.StatusBadRequest, p)
		return
	}
	identifier := r.PostForm.Get(choice.Field)
	var result struct{ Token string }
	err := ui.call(r, http.MethodPost, "/api/auth/login", map[string]string{choice.Field: identifier, "password": r.PostForm.Get("password")}, &result)
	if err != nil {
		p := signInPage(choice)
		p.Error, p.LoginIdentifier = err.Error(), identifier
		ui.render(w, http.StatusUnauthorized, p)
		return
	}
	setSession(w, r, result.Token, 3600)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (ui UI) logout(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if !ui.csrfOK(r, r.FormValue("_csrf")) {
		http.Error(w, "Access denied", 403)
		return
	}
	setSession(w, r, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

type screen struct {
	ui   UI
	r    *http.Request
	page *page
}

func (s screen) list(path string) []record {
	var data []record
	if err := s.ui.call(s.r, http.MethodGet, "/api/"+path, nil, &data); err != nil && s.page.Error == "" {
		s.page.Error = err.Error()
	}
	return data
}

func (s screen) object(path string) record {
	var data record
	if err := s.ui.call(s.r, http.MethodGet, "/api/"+path, nil, &data); err != nil && s.page.Error == "" {
		s.page.Error = err.Error()
	}
	return data
}

func val(x any) string {
	if x == nil {
		return ""
	}
	return fmt.Sprint(x)
}
func (r record) value(name string) string { return val(r[name]) }
func (r record) id() string               { return r.value("id") }
func number(s string) int64               { n, _ := strconv.ParseInt(s, 10, 64); return n }
func money(n int64) string                { return fmt.Sprintf("৳%d.%02d", n/100, n%100) }
func balance(r record) int64 {
	return number(r.value("principal")) + number(r.value("fine")) - number(r.value("principal_paid")) - number(r.value("fine_paid"))
}
func columns(r record, keys ...string) []string {
	cells := make([]string, len(keys))
	for i, key := range keys {
		cells[i] = r.value(key)
	}
	return cells
}
func table(title string, headers []string, data []record, keys ...string) section {
	t := section{Title: title, Headings: headers}
	for _, item := range data {
		t.Rows = append(t.Rows, row{Cells: columns(item, keys...)})
	}
	return t
}
func input(name, label, kind string) field { return field{Name: name, Label: label, Type: kind} }
func optional(f field) field               { f.Optional = true; return f }
func hidden(name, value string) field {
	return field{Name: name, Type: "hidden", Value: value, Optional: true}
}
func preset(f field, value string) field { f.Value = value; return f }
func choices(name, label string, data []record, keys ...string) field {
	return choicesBy(name, label, data, "id", keys...)
}
func choicesBy(name, label string, data []record, id string, keys ...string) field {
	f := input(name, label, "select")
	for _, r := range data {
		f.Options = append(f.Options, option{r.value(id), strings.Join(columns(r, keys...), " / ")})
	}
	return f
}
func options(name, label string, items ...option) field {
	return field{Name: name, Label: label, Type: "select", Options: items}
}
func postForm(action, label string, fields ...field) form {
	return form{Action: "/form/" + action, Label: label, Method: "post", Fields: fields,
		Multipart: action == "upload-note" || action == "upload-homework"}
}
func filter(view, label string, fields ...field) form {
	return form{Action: "/dashboard", Label: label, Method: "get", Fields: append([]field{hidden("view", view)}, fields...)}
}
func dashboardURL(view string, pairs ...string) string {
	q := url.Values{"view": {view}}
	for i := 0; i < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return "/dashboard?" + q.Encode()
}
func (s screen) add(sections ...section) { s.page.Sections = append(s.page.Sections, sections...) }
func (s screen) get(name string) string  { return s.r.URL.Query().Get(name) }
func (s screen) id(name string) string {
	value := s.get(name)
	if n, err := strconv.ParseUint(value, 10, 64); err != nil || n == 0 {
		return ""
	}
	return value
}
func isAdmin(role string) bool { return role == models.Admin || role == models.SuperAdmin }

func (ui UI) dashboard(w http.ResponseWriter, r *http.Request) {
	user, err := ui.user(r)
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	view := r.URL.Query().Get("view")
	if view == "admissions" {
		if user.Role != models.Admin {
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
		params, filters := r.URL.Query(), admissionFilters(r)
		cleaned := false
		for _, name := range []string{"status", "class_id", "section"} {
			if params.Has(name) && !filters.Has(name) {
				params.Del(name)
				cleaned = true
			}
		}
		if cleaned {
			http.Redirect(w, r, "/dashboard?"+params.Encode(), http.StatusSeeOther)
			return
		}
	}
	p := page{User: user, CSRF: ui.csrf(r), Title: "School dashboard", View: view}
	if r.URL.Query().Get("saved") == "1" {
		p.Message = "Saved."
	}
	s := screen{ui, r, &p}
	switch {
	case isAdmin(user.Role):
		s.admin()
	case user.Role == models.Teacher:
		s.teacher()
	case user.Role == models.Guardian:
		s.guardian()
	default:
		s.student()
	}
	ui.render(w, http.StatusOK, p)
}

func (s screen) navigation(items ...link) {
	for _, item := range items {
		s.page.Nav = append(s.page.Nav, link{item.Label, dashboardURL(item.URL)})
	}
	valid := false
	for _, item := range items {
		if s.page.View == item.URL {
			valid = true
		}
	}
	if !valid {
		s.page.View = items[0].URL
	}
}
