package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ===================== Public (anyone can use) =====================

// overview gives the numbers shown on the home page.
func overview(w http.ResponseWriter, r *http.Request) {
	var students, teachers int
	db.QueryRow("SELECT COUNT(*) FROM students").Scan(&students)
	db.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teachers)

	passed, total := 0, 0
	exam := latestExamID()
	ids := studentIDs("")
	for _, id := range ids {
		if gpa, ok := studentGPA(id, exam); ok {
			total++
			if gpa > 0 {
				passed++
			}
		}
	}
	passRate := 0.0
	if total > 0 {
		passRate = round2(float64(passed) * 100 / float64(total))
	}
	sendJSON(w, 200, map[string]any{
		"students": students, "teachers": teachers, "classes": 8, "pass_rate": passRate,
	})
}

func studentIDs(where string, args ...any) []int {
	rows, err := db.Query("SELECT id FROM students "+where, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ids := []int{}
	for rows.Next() {
		var id int
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

// visitors counts each browser once a day. The cookie remembers that it was counted.
func visitors(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie("tkni_visited"); err != nil {
		db.Exec("UPDATE settings SET value = CAST(value AS INTEGER) + 1 WHERE key = 'visitors'")
		http.SetCookie(w, &http.Cookie{Name: "tkni_visited", Value: "1", Path: "/", MaxAge: 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	var count int
	db.QueryRow("SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'visitors'").Scan(&count)
	sendJSON(w, 200, map[string]int{"visitors": count})
}

type Teacher struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Designation   string `json:"designation"`
	Subject       string `json:"subject"`
	Qualification string `json:"qualification"`
	Email         string `json:"email"`
}

func listTeachers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, name, designation, subject, qualification, email FROM teachers ORDER BY id")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []Teacher{}
	for rows.Next() {
		var t Teacher
		rows.Scan(&t.ID, &t.Name, &t.Designation, &t.Subject, &t.Qualification, &t.Email)
		list = append(list, t)
	}
	sendJSON(w, 200, list)
}

type Notice struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Category  string `json:"category"`
	PostedOn  string `json:"posted_on"`
	Important bool   `json:"important"`
}

func listNotices(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, title, body, category, posted_on, important FROM notices ORDER BY posted_on DESC, id DESC")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []Notice{}
	for rows.Next() {
		var n Notice
		rows.Scan(&n.ID, &n.Title, &n.Body, &n.Category, &n.PostedOn, &n.Important)
		list = append(list, n)
	}
	sendJSON(w, 200, list)
}

func addAdmission(w http.ResponseWriter, r *http.Request) {
	var f struct {
		StudentName string `json:"student_name"`
		Class       int    `json:"class"`
		ParentName  string `json:"parent_name"`
		Phone       string `json:"phone"`
		Message     string `json:"message"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.StudentName) == "" || strings.TrimSpace(f.ParentName) == "" || strings.TrimSpace(f.Phone) == "" {
		sendError(w, 400, "Please fill in the student's name, parent's name and phone number")
		return
	}
	if f.Class < 3 || f.Class > 9 {
		sendError(w, 400, "Admission is open for classes 3 to 9")
		return
	}
	db.Exec("INSERT INTO admissions (student_name, class, parent_name, phone, message) VALUES (?, ?, ?, ?, ?)",
		f.StudentName, f.Class, f.ParentName, f.Phone, f.Message)
	sendJSON(w, 201, map[string]string{"message": "Thank you! The school office will call you soon."})
}

func addMessage(w http.ResponseWriter, r *http.Request) {
	var f struct{ Name, Email, Subject, Message string }
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" || !strings.Contains(f.Email, "@") || strings.TrimSpace(f.Message) == "" {
		sendError(w, 400, "Please fill in your name, a valid email and a message")
		return
	}
	db.Exec("INSERT INTO messages (name, email, subject, message) VALUES (?, ?, ?, ?)", f.Name, f.Email, f.Subject, f.Message)
	sendJSON(w, 201, map[string]string{"message": "Message sent. We will reply within two working days."})
}

// publicResult lets anyone check a result with the roll number (no private details).
func publicResult(w http.ResponseWriter, r *http.Request) {
	s, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "No student found with this roll number")
		return
	}
	results, _ := examResults(s.ID, s.Class)
	sendJSON(w, 200, map[string]any{
		"roll": s.Roll, "name": s.Name, "class": s.Class, "section": s.Section, "results": results,
	})
}

// ===================== Student Management System (admin only) =====================

type Student struct {
	ID          int     `json:"id"`
	Roll        string  `json:"roll"`
	Name        string  `json:"name"`
	Class       int     `json:"class"`
	Section     int     `json:"section"`
	ClassRoll   int     `json:"class_roll"`
	Gender      string  `json:"gender"`
	DateOfBirth string  `json:"date_of_birth"`
	Religion    string  `json:"religion"`
	FatherName  string  `json:"father_name"`
	MotherName  string  `json:"mother_name"`
	BloodGroup  string  `json:"blood_group"`
	Phone       string  `json:"phone"`
	Address     string  `json:"address"`
	GPA         float64 `json:"gpa"`
	Grade       string  `json:"grade"`
}

const studentColumns = "id, roll, name, class, section, class_roll, gender, date_of_birth, religion, father_name, mother_name, blood_group, phone, address"

func scanStudent(row interface{ Scan(...any) error }) (Student, error) {
	var s Student
	err := row.Scan(&s.ID, &s.Roll, &s.Name, &s.Class, &s.Section, &s.ClassRoll, &s.Gender, &s.DateOfBirth,
		&s.Religion, &s.FatherName, &s.MotherName, &s.BloodGroup, &s.Phone, &s.Address)
	return s, err
}

func findStudent(roll string) (Student, error) {
	return scanStudent(db.QueryRow("SELECT "+studentColumns+" FROM students WHERE roll = ?", roll))
}

// rollCode makes the roll number: class code + section code + roll, e.g. class 9, section 01, roll 3 = 090103
func rollCode(class, section, classRoll int) string {
	return fmt.Sprintf("%02d%02d%02d", class, section, classRoll)
}

func listStudents(w http.ResponseWriter, r *http.Request) {
	where, args := []string{"1=1"}, []any{}
	if c, err := strconv.Atoi(r.URL.Query().Get("class")); err == nil {
		where, args = append(where, "class = ?"), append(args, c)
	}
	if s, err := strconv.Atoi(r.URL.Query().Get("section")); err == nil {
		where, args = append(where, "section = ?"), append(args, s)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(name LIKE ? OR roll LIKE ? OR father_name LIKE ? OR mother_name LIKE ? OR blood_group = ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like, like, strings.ToUpper(q))
	}
	rows, err := db.Query("SELECT "+studentColumns+" FROM students WHERE "+strings.Join(where, " AND ")+" ORDER BY roll", args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	list := []Student{}
	for rows.Next() {
		if s, err := scanStudent(rows); err == nil {
			list = append(list, s)
		}
	}
	rows.Close()

	exam := latestExamID()
	for i := range list {
		list[i].GPA, _ = studentGPA(list[i].ID, exam)
		list[i].Grade = gradeForGPA(list[i].GPA)
	}
	sendJSON(w, 200, list)
}

func getStudent(w http.ResponseWriter, r *http.Request) {
	s, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "Student not found")
		return
	}
	results, err := examResults(s.ID, s.Class)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if len(results) > 0 {
		s.GPA, s.Grade = results[0].GPA, results[0].Grade
	}
	sendJSON(w, 200, map[string]any{"student": s, "results": results, "subjects": subjectsFor(s.Class)})
}

func validStudent(s *Student) string {
	s.Name = strings.TrimSpace(s.Name)
	switch {
	case s.Name == "":
		return "Name is required"
	case s.Class < 3 || s.Class > 10:
		return "Class must be from 3 to 10"
	case s.Section != 1 && s.Section != 2:
		return "Section must be 01 or 02"
	case s.ClassRoll < 1 || s.ClassRoll > 99:
		return "Roll must be from 1 to 99"
	}
	if s.Gender == "" {
		s.Gender = "Male"
	}
	s.Roll = rollCode(s.Class, s.Section, s.ClassRoll)
	return ""
}

func addStudent(w http.ResponseWriter, r *http.Request) {
	var s Student
	if readJSON(r, &s) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	if msg := validStudent(&s); msg != "" {
		sendError(w, 400, msg)
		return
	}
	_, err := db.Exec(`INSERT INTO students (roll, name, class, section, class_roll, gender, date_of_birth, religion,
		father_name, mother_name, blood_group, phone, address) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.Roll, s.Name, s.Class, s.Section, s.ClassRoll, s.Gender, s.DateOfBirth, s.Religion,
		s.FatherName, s.MotherName, s.BloodGroup, s.Phone, s.Address)
	if err != nil {
		sendError(w, 409, "Roll "+s.Roll+" is already taken in this class and section")
		return
	}
	sendJSON(w, 201, s)
}

func updateStudent(w http.ResponseWriter, r *http.Request) {
	old, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "Student not found")
		return
	}
	var s Student
	if readJSON(r, &s) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	if msg := validStudent(&s); msg != "" {
		sendError(w, 400, msg)
		return
	}
	_, err = db.Exec(`UPDATE students SET roll=?, name=?, class=?, section=?, class_roll=?, gender=?, date_of_birth=?,
		religion=?, father_name=?, mother_name=?, blood_group=?, phone=?, address=? WHERE id=?`,
		s.Roll, s.Name, s.Class, s.Section, s.ClassRoll, s.Gender, s.DateOfBirth, s.Religion,
		s.FatherName, s.MotherName, s.BloodGroup, s.Phone, s.Address, old.ID)
	if err != nil {
		sendError(w, 409, "Roll "+s.Roll+" is already taken in this class and section")
		return
	}
	// if the class changed, keep only marks for subjects the new class has
	if old.Class != s.Class {
		keep := subjectsFor(s.Class)
		marks := strings.TrimSuffix(strings.Repeat("?,", len(keep)), ",")
		args := []any{old.ID}
		for _, k := range keep {
			args = append(args, k)
		}
		db.Exec("DELETE FROM marks WHERE student_id = ? AND subject NOT IN ("+marks+")", args...)
	}
	s.ID = old.ID
	sendJSON(w, 200, s)
}

func deleteStudent(w http.ResponseWriter, r *http.Request) {
	res, _ := db.Exec("DELETE FROM students WHERE roll = ?", r.PathValue("roll"))
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Student not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// saveMarks saves a whole marksheet for one exam: {"exam_id": 2, "marks": {"Bangla": 78, ...}}
func saveMarks(w http.ResponseWriter, r *http.Request) {
	s, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "Student not found")
		return
	}
	var f struct {
		ExamID int            `json:"exam_id"`
		Marks  map[string]int `json:"marks"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	var exists int
	if db.QueryRow("SELECT 1 FROM exams WHERE id = ?", f.ExamID).Scan(&exists) == sql.ErrNoRows {
		sendError(w, 400, "Unknown exam")
		return
	}
	allowed := map[string]bool{}
	for _, sub := range subjectsFor(s.Class) {
		allowed[sub] = true
	}
	tx, _ := db.Begin()
	defer tx.Rollback()
	for subject, mark := range f.Marks {
		if !allowed[subject] || mark < 0 || mark > 100 {
			sendError(w, 400, "Marks must be from 0 to 100 for "+subject)
			return
		}
		tx.Exec(`INSERT INTO marks (student_id, exam_id, subject, obtained) VALUES (?, ?, ?, ?)
			ON CONFLICT (student_id, exam_id, subject) DO UPDATE SET obtained = excluded.obtained`, s.ID, f.ExamID, subject, mark)
	}
	tx.Commit()
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func listExams(w http.ResponseWriter, r *http.Request) {
	rows, _ := db.Query("SELECT id, name, held FROM exams ORDER BY id DESC")
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int
		var name, held string
		rows.Scan(&id, &name, &held)
		list = append(list, map[string]any{"id": id, "name": name, "held": held})
	}
	sendJSON(w, 200, list)
}

// dashboard gives the numbers and charts for the management dashboard.
func dashboard(w http.ResponseWriter, r *http.Request) {
	exam := latestExamID()
	type classInfo struct {
		Class    int     `json:"class"`
		Students int     `json:"students"`
		AvgGPA   float64 `json:"avg_gpa"`
		Passed   int     `json:"passed"`
	}
	classes := []classInfo{}
	grades := map[string]int{}
	total, passed := 0, 0
	sumGPA := 0.0
	for c := 3; c <= 10; c++ {
		info := classInfo{Class: c}
		sum := 0.0
		for _, id := range studentIDs("WHERE class = ?", c) {
			info.Students++
			gpa, _ := studentGPA(id, exam)
			sum += gpa
			grades[gradeForGPA(gpa)]++
			if gpa > 0 {
				info.Passed++
			}
		}
		if info.Students > 0 {
			info.AvgGPA = round2(sum / float64(info.Students))
		}
		total += info.Students
		passed += info.Passed
		sumGPA += sum
		classes = append(classes, info)
	}

	blood := map[string]int{}
	rows, _ := db.Query("SELECT blood_group, COUNT(*) FROM students GROUP BY blood_group")
	for rows.Next() {
		var g string
		var n int
		rows.Scan(&g, &n)
		blood[g] = n
	}
	rows.Close()

	var teachers, admissions, messages int
	db.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teachers)
	db.QueryRow("SELECT COUNT(*) FROM admissions").Scan(&admissions)
	db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&messages)

	avg, rate := 0.0, 0.0
	if total > 0 {
		avg, rate = round2(sumGPA/float64(total)), round2(float64(passed)*100/float64(total))
	}
	sendJSON(w, 200, map[string]any{
		"students": total, "teachers": teachers, "avg_gpa": avg, "pass_rate": rate,
		"admissions": admissions, "messages": messages,
		"classes": classes, "grades": grades, "blood_groups": blood,
	})
}

// inbox lists admission requests and contact messages sent from the home page.
func inbox(w http.ResponseWriter, r *http.Request) {
	admissions := []map[string]any{}
	rows, _ := db.Query("SELECT id, student_name, class, parent_name, phone, message, created_at FROM admissions ORDER BY id DESC")
	for rows.Next() {
		var id, class int
		var name, parent, phone, msg, at string
		rows.Scan(&id, &name, &class, &parent, &phone, &msg, &at)
		admissions = append(admissions, map[string]any{"id": id, "student_name": name, "class": class, "parent_name": parent, "phone": phone, "message": msg, "created_at": at})
	}
	rows.Close()

	messages := []map[string]any{}
	rows, _ = db.Query("SELECT id, name, email, subject, message, created_at FROM messages ORDER BY id DESC")
	for rows.Next() {
		var id int
		var name, email, subject, msg, at string
		rows.Scan(&id, &name, &email, &subject, &msg, &at)
		messages = append(messages, map[string]any{"id": id, "name": name, "email": email, "subject": subject, "message": msg, "created_at": at})
	}
	rows.Close()
	sendJSON(w, 200, map[string]any{"admissions": admissions, "messages": messages})
}

func addNotice(w http.ResponseWriter, r *http.Request) {
	var n Notice
	if readJSON(r, &n) != nil || strings.TrimSpace(n.Title) == "" || strings.TrimSpace(n.Body) == "" {
		sendError(w, 400, "Title and details are required")
		return
	}
	if n.Category == "" {
		n.Category = "General"
	}
	res, err := db.Exec("INSERT INTO notices (title, body, category, posted_on, important) VALUES (?, ?, ?, date('now'), ?)",
		n.Title, n.Body, n.Category, n.Important)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	id, _ := res.LastInsertId()
	n.ID = int(id)
	sendJSON(w, 201, n)
}

func deleteNotice(w http.ResponseWriter, r *http.Request) {
	db.Exec("DELETE FROM notices WHERE id = ?", r.PathValue("id"))
	sendJSON(w, 200, map[string]bool{"ok": true})
}
