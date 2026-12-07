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
	var students, teachers, classes int
	db.QueryRow("SELECT COUNT(*) FROM students").Scan(&students)
	db.QueryRow("SELECT COUNT(*) FROM teachers WHERE is_active = 1").Scan(&teachers)
	db.QueryRow("SELECT COUNT(*) FROM classes").Scan(&classes)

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
		"students": students, "teachers": teachers, "classes": classes, "pass_rate": passRate,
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
	TeacherCode   string `json:"teacher_code,omitempty"`
	Name          string `json:"name"`
	Designation   string `json:"designation"`
	Subject       string `json:"subject"`
	Qualification string `json:"qualification"`
	Email         string `json:"email"`
}

func listTeachers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, COALESCE(teacher_code, ''), name, designation, subject, qualification, email FROM teachers WHERE is_active = 1 ORDER BY id")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []Teacher{}
	for rows.Next() {
		var t Teacher
		rows.Scan(&t.ID, &t.TeacherCode, &t.Name, &t.Designation, &t.Subject, &t.Qualification, &t.Email)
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
		"roll": s.Roll, "name": s.Name, "class": s.Class, "section": s.Section, "section_name": s.SectionName, "results": results,
	})
}

// ===================== Student Management System (admin only) =====================

type Student struct {
	ID                int     `json:"id"`
	Roll              string  `json:"roll"`
	Name              string  `json:"name"`
	Class             int     `json:"class"`
	Section           int     `json:"section"`
	ClassRoll         int     `json:"class_roll"`
	ClassID           int     `json:"class_id"`
	SectionID         int     `json:"section_id"`
	AcademicSessionID int     `json:"academic_session_id"`
	ClassName         string  `json:"class_name,omitempty"`
	SectionName       string  `json:"section_name,omitempty"`
	SessionName       string  `json:"session_name,omitempty"`
	Gender            string  `json:"gender"`
	DateOfBirth       string  `json:"date_of_birth"`
	Religion          string  `json:"religion"`
	FatherName        string  `json:"father_name"`
	MotherName        string  `json:"mother_name"`
	BloodGroup        string  `json:"blood_group"`
	Phone             string  `json:"phone"`
	Address           string  `json:"address"`
	AdmissionDate     string  `json:"admission_date,omitempty"`
	GPA               float64 `json:"gpa"`
	Grade             string  `json:"grade"`
}

const studentColumns = `s.id, s.roll, s.name, s.class, s.section, s.class_roll,
	COALESCE(s.class_id, 0), COALESCE(s.section_id, 0), COALESCE(s.academic_session_id, 0),
	COALESCE(c.name, 'Class ' || s.class), COALESCE(sec.name, 'Section ' || s.section), COALESCE(ses.name, ''),
	s.gender, s.date_of_birth, s.religion, s.father_name, s.mother_name, s.blood_group, s.phone, s.address,
	COALESCE(sca.created_at, '')`

const studentJoins = `LEFT JOIN classes c ON c.id = s.class_id
	LEFT JOIN sections sec ON sec.id = s.section_id
	LEFT JOIN academic_sessions ses ON ses.id = s.academic_session_id
	LEFT JOIN student_class_assignments sca ON sca.student_id = s.id AND sca.academic_session_id = s.academic_session_id`

func scanStudent(row interface{ Scan(...any) error }) (Student, error) {
	var s Student
	err := row.Scan(&s.ID, &s.Roll, &s.Name, &s.Class, &s.Section, &s.ClassRoll,
		&s.ClassID, &s.SectionID, &s.AcademicSessionID,
		&s.ClassName, &s.SectionName, &s.SessionName,
		&s.Gender, &s.DateOfBirth, &s.Religion, &s.FatherName, &s.MotherName, &s.BloodGroup, &s.Phone, &s.Address,
		&s.AdmissionDate)
	return s, err
}

func findStudent(roll string) (Student, error) {
	return scanStudent(db.QueryRow("SELECT "+studentColumns+" FROM students s "+studentJoins+" WHERE s.roll = ? ORDER BY COALESCE(ses.is_active, 0) DESC, s.id DESC LIMIT 1", roll))
}

func findStudentByID(id int) (Student, error) {
	return scanStudent(db.QueryRow("SELECT "+studentColumns+" FROM students s "+studentJoins+" WHERE s.id = ?", id))
}

// rollCode makes the roll number: class code + section code + roll, e.g. class 9, section 01, roll 3 = 090103
func rollCode(class, section, classRoll int) string {
	return fmt.Sprintf("%02d%02d%02d", class, section, classRoll)
}

func activeSessionID() int {
	var id int
	db.QueryRow("SELECT id FROM academic_sessions WHERE is_active = 1 ORDER BY id DESC LIMIT 1").Scan(&id)
	if id == 0 {
		db.QueryRow("SELECT id FROM academic_sessions ORDER BY id DESC LIMIT 1").Scan(&id)
	}
	return id
}

func listStudents(w http.ResponseWriter, r *http.Request) {
	where, args := []string{"1=1"}, []any{}
	if c, err := strconv.Atoi(r.URL.Query().Get("class")); err == nil && c > 0 {
		where, args = append(where, "s.class = ?"), append(args, c)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "s.class_id = ?"), append(args, cid)
	}
	if sec, err := strconv.Atoi(r.URL.Query().Get("section")); err == nil && sec > 0 {
		where, args = append(where, "s.section = ?"), append(args, sec)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "s.section_id = ?"), append(args, sid)
	}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "s.academic_session_id = ?"), append(args, sesID)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(s.name LIKE ? OR s.roll LIKE ? OR s.father_name LIKE ? OR s.mother_name LIKE ? OR s.blood_group = ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like, like, strings.ToUpper(q))
	}
	rows, err := db.Query("SELECT "+studentColumns+" FROM students s "+studentJoins+" WHERE "+strings.Join(where, " AND ")+" ORDER BY s.roll", args...)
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

func addStudent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Student
		SubjectIDs []int `json:"subject_ids"`
	}
	if readJSON(r, &body) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	s := body.Student
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		sendError(w, 400, "Name is required")
		return
	}
	if s.Gender == "" {
		s.Gender = "Male"
	}

	// Never trust roll or class_roll submitted by the frontend:
	// recalculate and validate everything inside a serialized transaction.
	s.Roll = ""
	s.ClassRoll = 0

	studentWriteMu.Lock()
	defer studentWriteMu.Unlock()

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	rSesID, rClsID, rSecID, clsCode, secCode, _, _, errMsg := validateStudentPlacement(
		tx, s.AcademicSessionID, s.ClassID, s.SectionID, s.Class, s.Section,
	)
	if errMsg != "" {
		sendError(w, 400, errMsg)
		return
	}

	nextClassRoll, err := computeNextClassRoll(tx, rSesID, rClsID, rSecID, clsCode, secCode)
	if err != nil {
		sendError(w, 409, err.Error())
		return
	}

	s.AcademicSessionID = rSesID
	s.ClassID = rClsID
	s.SectionID = rSecID
	s.Class = clsCode
	s.Section = secCode
	s.ClassRoll = nextClassRoll
	s.Roll = rollCode(clsCode, secCode, nextClassRoll)

	res, err := tx.Exec(`INSERT INTO students (roll, name, class, section, class_roll, class_id, section_id, academic_session_id,
		gender, date_of_birth, religion, father_name, mother_name, blood_group, phone, address)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.Roll, s.Name, s.Class, s.Section, s.ClassRoll, s.ClassID, s.SectionID, s.AcademicSessionID,
		s.Gender, s.DateOfBirth, s.Religion, s.FatherName, s.MotherName, s.BloodGroup, s.Phone, s.Address)
	if err != nil {
		sendError(w, 409, "Roll "+s.Roll+" is already taken in this class, section and academic session")
		return
	}
	sid, _ := res.LastInsertId()
	s.ID = int(sid)

	if _, err := tx.Exec(`INSERT INTO student_class_assignments (student_id, class_id, section_id, academic_session_id, class_roll, is_current)
		VALUES (?, ?, ?, ?, ?, 1)
		ON CONFLICT (student_id, academic_session_id) DO UPDATE SET
		class_id = excluded.class_id, section_id = excluded.section_id, class_roll = excluded.class_roll, is_current = 1, updated_at = datetime('now')`,
		s.ID, s.ClassID, s.SectionID, s.AcademicSessionID, s.ClassRoll); err != nil {
		sendError(w, 409, "Roll is already assigned in this section and academic session")
		return
	}

	if len(body.SubjectIDs) > 0 {
		for _, subID := range body.SubjectIDs {
			if subID > 0 {
				tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
					VALUES (?, ?, ?, ?, ?)`, s.ID, subID, s.ClassID, s.SectionID, s.AcademicSessionID)
			}
		}
	} else {
		tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
			SELECT ?, cs.subject_id, ?, ?, ?
			FROM class_subjects cs WHERE cs.class_id = ?`,
			s.ID, s.ClassID, s.SectionID, s.AcademicSessionID, s.ClassID)
	}

	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "STUDENT_ADMITTED", "student", s.ID,
		fmt.Sprintf("Admitted %s with generated roll %s (session=%d, class_id=%d, section_id=%d)", s.Name, s.Roll, s.AcademicSessionID, s.ClassID, s.SectionID))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	created, err := findStudentByID(s.ID)
	if err == nil {
		s = created
	}
	sendJSON(w, 201, s)
}

// updateStudent edits only student profile fields. Existing roll numbers, class, section,
// and academic session are never regenerated or changed by profile edits; use the transfer/assignment workflow for transfers.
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
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		sendError(w, 400, "Name is required")
		return
	}
	if s.Gender == "" {
		s.Gender = old.Gender
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE students SET name=?, gender=?, date_of_birth=?, religion=?, father_name=?, mother_name=?, blood_group=?, phone=?, address=? WHERE id=?`,
		s.Name, s.Gender, s.DateOfBirth, s.Religion, s.FatherName, s.MotherName, s.BloodGroup, s.Phone, s.Address, old.ID)
	if err != nil {
		sendError(w, 500, "Failed to update student profile")
		return
	}

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	updated, err := findStudentByID(old.ID)
	if err == nil {
		s = updated
	} else {
		s = old
	}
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
		ID       int     `json:"id"`
		Class    int     `json:"class"`
		Name     string  `json:"name"`
		Students int     `json:"students"`
		Sections int     `json:"sections"`
		AvgGPA   float64 `json:"avg_gpa"`
		Passed   int     `json:"passed"`
	}

	cRows, err := db.Query(`SELECT c.id, c.code, c.name, (SELECT COUNT(*) FROM sections s WHERE s.class_id = c.id)
		FROM classes c ORDER BY c.code`)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	var classDefs []classInfo
	for cRows.Next() {
		var ci classInfo
		cRows.Scan(&ci.ID, &ci.Class, &ci.Name, &ci.Sections)
		classDefs = append(classDefs, ci)
	}
	cRows.Close()

	classes := []classInfo{}
	grades := map[string]int{}
	total, passed := 0, 0
	sumGPA := 0.0
	for _, info := range classDefs {
		sum := 0.0
		for _, id := range studentIDs("WHERE class = ?", info.Class) {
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

	var teachers, activeTeachers, sections, admissions, messages int
	db.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teachers)
	db.QueryRow("SELECT COUNT(*) FROM teachers WHERE is_active = 1").Scan(&activeTeachers)
	db.QueryRow("SELECT COUNT(*) FROM sections").Scan(&sections)
	db.QueryRow("SELECT COUNT(*) FROM admissions").Scan(&admissions)
	db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&messages)

	avg, rate := 0.0, 0.0
	if total > 0 {
		avg, rate = round2(sumGPA/float64(total)), round2(float64(passed)*100/float64(total))
	}
	sendJSON(w, 200, map[string]any{
		"students": total, "teachers": teachers, "active_teachers": activeTeachers,
		"class_count": len(classes), "section_count": sections,
		"avg_gpa": avg, "pass_rate": rate,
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
