package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"school/backend/models"
)

var days = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func dayName(value string) string {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n >= len(days) {
		return value
	}
	return days[n]
}

func dayChoices() field {
	var values []option
	for i, name := range days {
		values = append(values, option{strconv.Itoa(i), name})
	}
	return options("weekday", "Day", values...)
}

func dhakaNow() time.Time { return time.Now().In(time.FixedZone("Dhaka", 6*60*60)) }
func query(path, key, value string) string {
	if value == "" {
		return path
	}
	return path + "?" + url.Values{key: {value}}.Encode()
}
func credentials(idLabel string) []field {
	return []field{input("full_name", "Full name", "text"), input("account_id", idLabel, "text"), input("password", "Password", "password")}
}
func removeRows(t *section, data []record, action string) {
	t.Headings = append(t.Headings, "Action")
	for i, item := range data {
		t.Rows[i].Forms = []form{postForm(action, "Remove", hidden("id", item.id()))}
	}
}
func allocationsField(data []record) field {
	return choices("allocation_id", "Allocation", data, "class_name", "section_name", "subject_name", "teacher_name")
}
func sectionField(data []record) field { return choices("section_id", "Section", data, "name") }

func (s screen) admin() {
	s.page.Title = "Admin dashboard"
	nav := []link{{"Academic setup", "academic"}}
	if s.page.User.Role == models.Admin {
		nav = append(nav, link{"Admissions", "admissions"})
	}
	nav = append(nav, link{"Accounts", "accounts"}, link{"Allocations", "allocations"}, link{"Routine", "routine"}, link{"Notices", "notices"},
		link{"Face enrollment", "faces"}, link{"Cash counter", "fees"}, link{"Academic years", "years"}, link{"Guardians", "guardians"}, link{"Reports", "reports"}, link{"Notes", "notes"})
	s.navigation(nav...)
	switch s.page.View {
	case "academic":
		classes := s.list("classes")
		selected := s.id("class_id")
		c := table("Classes", []string{"Name"}, classes, "name")
		c.Forms = []form{postForm("class", "Create class", input("name", "Class name", "text"))}
		removeRows(&c, classes, "delete-class")
		sections := s.list(query("sections", "class_id", selected))
		a := table("Sections", []string{"Name", "Class ID"}, sections, "name", "class_id")
		class := preset(choices("class_id", "Class", classes, "name"), selected)
		a.Forms = []form{filter("academic", "Filter sections", optional(class)), postForm("section", "Create section", class, input("name", "Section name", "text"))}
		removeRows(&a, sections, "delete-section")
		subjects := s.list("subjects")
		b := table("Subjects", []string{"Name", "Code"}, subjects, "name", "code")
		b.Forms = []form{postForm("subject", "Create subject", input("name", "Subject", "text"), input("code", "Code", "text"))}
		removeRows(&b, subjects, "delete-subject")
		s.add(c, a, b)
		s.manageCurriculum(selected, classes, subjects)
	case "admissions":
		s.admissions()
	case "accounts":
		s.manageTeachers()
		students := s.list("students")
		p := table("Student accounts", []string{"Name", "Registration number"}, students, "full_name", "registration_number")
		if s.page.User.Role == models.Admin {
			p.Headings = append(p.Headings, "Admission status")
			for i, student := range students {
				p.Rows[i].Cells = append(p.Rows[i].Cells, admissionStatusLabel(student.value("admission_status")))
			}
			p.Links = []link{{"Manage admissions", dashboardURL("admissions")}}
		}
		enrolled := s.list("enrollments")
		s.add(p, table("Enrollments", []string{"Student", "Class", "Section", "Roll"}, enrolled, "full_name", "class_name", "section_name", "roll_no"))
		if s.page.User.Role == models.SuperAdmin {
			admins := table("Assistant admins", []string{"Name", "Admin ID"}, s.list("admin/users?role=ADMIN"), "full_name", "account_id")
			admins.Forms = []form{postForm("admin", "Create assistant admin", credentials("Admin ID")...)}
			s.add(admins)
		}
	case "allocations":
		s.manageAllocations()
	case "routine":
		data := s.list("routine")
		t := routineTable(data, true)
		t.Forms = []form{postForm("routine", "Add class to routine", allocationsField(s.list("allocations")), dayChoices(),
			input("starts_at", "Starts at (Dhaka)", "time"), input("ends_at", "Ends at (Dhaka)", "time"))}
		removeRows(&t, data, "delete-routine")
		s.add(t)
	case "notices":
		data := s.list("notices")
		t := table("Notices", []string{"Class", "Section", "Title", "Message"}, data, "class_name", "section_name", "title", "message")
		class := s.id("class_id")
		t.Forms = []form{filter("notices", "Load class sections", choices("class_id", "Class", s.list("classes"), "name"))}
		if class != "" {
			t.Forms = append(t.Forms, postForm("notice", "Publish notice", hidden("class_id", class),
				optional(sectionField(s.list(query("sections", "class_id", class)))), input("title", "Title", "text"), input("message", "Message", "textarea")))
		}
		removeRows(&t, data, "delete-notice")
		s.add(t)
	case "faces":
		data := s.list("enrollments")
		s.add(section{Title: "Student face enrollment", Camera: true, Enrollment: true, CameraChoices: choicesBy("student", "Student", data, "user_id", "full_name", "class_name", "section_name", "roll_no").Options})
	case "fees":
		s.fees("", true)
	case "years":
		s.years()
	case "guardians":
		s.manageGuardians()
	case "reports":
		s.reports()
	case "notes":
		s.notes(false, false)
	}
}

func (s screen) manageTeachers() {
	teachers := s.list("teachers")
	subjects := s.list("subjects")
	t := table("Teachers", []string{"Name", "Teacher Registration ID", "Subjects", "Mobile Number", "Status", "Action"}, teachers,
		"full_name", "account_id", "", "mobile_number", "teacher_status")
	editedID := s.id("teacher_id")
	var submitted record
	if action := s.r.PathValue("action"); action == "teacher" || action == "edit-teacher" {
		submitted = record{
			"full_name": s.r.PostForm.Get("full_name"), "account_id": s.r.PostForm.Get("account_id"),
			"mobile_number": s.r.PostForm.Get("mobile_number"), "teacher_status": s.r.PostForm.Get("teacher_status"),
			"submitted_subject_ids": s.r.PostForm["subject_ids"],
		}
		if action == "edit-teacher" {
			editedID = s.r.PostForm.Get("id")
		}
	}
	var selected record
	for i, teacher := range teachers {
		_, names := teacherSubjectSelection(teacher)
		t.Rows[i].Cells[2] = strings.Join(names, ", ")
		status := "Active"
		if teacher.value("teacher_status") == models.TeacherOnLeave {
			status = "On Leave"
		}
		t.Rows[i].Cells[4] = status
		t.Rows[i].Links = []link{{"Edit teacher", dashboardURL("accounts", "teacher_id", teacher.id())}}
		if teacher.id() == editedID {
			selected = teacher
		}
	}
	if editedID == "" {
		fields := append(teacherDetailsFields(submitted, subjects, false), input("password", "Password", "password"))
		t.Forms = []form{postForm("teacher", "Create teacher", fields...)}
	} else if selected != nil {
		if submitted != nil {
			selected = submitted
		}
		fields := append(teacherDetailsFields(selected, subjects, true), hidden("id", editedID), preset(options("teacher_status", "Status",
			option{models.TeacherActive, "Active"}, option{models.TeacherOnLeave, "On Leave"}), selected.value("teacher_status")),
			optional(input("password", "New Password", "password")))
		s.add(section{Title: "Edit teacher", Links: []link{{"Back to teachers", dashboardURL("accounts")}},
			Forms: []form{postForm("edit-teacher", "Save Changes", fields...)}})
	} else if s.page.Error == "" {
		s.page.Error = "Teacher not found"
	}
	s.add(t)
}

func teacherDetailsFields(teacher record, subjects []record, editing bool) []field {
	mobile := preset(input("mobile_number", "Mobile Number", "tel"), teacher.value("mobile_number"))
	mobile.Optional = editing
	selected, _ := teacherSubjectSelection(teacher)
	subject := choices("subject_ids", "Subjects (select at least one)", subjects, "name")
	subject.Type, subject.Selected = "checkboxes", selected
	return []field{
		preset(input("full_name", "Teacher Name", "text"), teacher.value("full_name")),
		preset(input("account_id", "Teacher Registration ID", "text"), teacher.value("account_id")),
		mobile,
		subject,
	}
}

func teacherSubjectSelection(teacher record) (map[string]bool, []string) {
	selected := make(map[string]bool)
	if submitted, ok := teacher["submitted_subject_ids"].([]string); ok {
		for _, id := range submitted {
			selected[id] = true
		}
		return selected, nil
	}
	var names []string
	if subjects, ok := teacher["subjects"].([]any); ok {
		for _, subject := range subjects {
			if item, ok := subject.(map[string]any); ok {
				selected[val(item["id"])] = true
				names = append(names, val(item["name"]))
			}
		}
	}
	return selected, names
}

func routineTable(data []record, staff bool) section {
	var t section
	if staff {
		t = table("Class routine", []string{"Day", "Starts", "Ends", "Subject", "Teacher", "Class", "Section"}, data, "weekday", "starts_at", "ends_at", "subject", "teacher", "class_name", "section_name")
	} else {
		t = table("Class routine", []string{"Day", "Starts", "Ends", "Subject", "Teacher"}, data, "weekday", "starts_at", "ends_at", "subject", "teacher")
	}
	for i := range t.Rows {
		t.Rows[i].Cells[0] = dayName(t.Rows[i].Cells[0])
	}
	return t
}

func (s screen) years() {
	items := s.list("academic-years")
	t := table("Academic years", []string{"Year", "Starts", "Ends"}, items, "name", "starts_on", "ends_on")
	t.Forms = []form{postForm("year", "Add academic year", input("name", "Year", "text"), input("starts_on", "Starts on", "date"), input("ends_on", "Ends on", "date"))}
	class := s.id("class_id")
	p := table("Promotion history", []string{"Student", "From year", "To year", "Old class", "Old section", "Old roll", "New class", "New section", "New roll"},
		s.list("promotions"), "full_name", "from_year", "to_year", "from_class", "from_section", "from_roll_no", "to_class", "to_section", "to_roll_no")
	p.Forms = []form{filter("years", "Load target sections", choices("class_id", "New class", s.list("classes"), "name"))}
	if class != "" {
		p.Forms = append(p.Forms, postForm("promotion", "Promote student", hidden("class_id", class),
			choices("student_id", "Student", s.list("students"), "full_name", "registration_number"), choices("from_year_id", "From year", items, "name"),
			choices("to_year_id", "To year", items, "name"), sectionField(s.list(query("sections", "class_id", class))), input("roll_no", "New roll", "text")))
	}
	s.add(t, p)
}

func (s screen) manageGuardians() {
	accounts := s.list("guardians")
	g := table("Guardian accounts", []string{"Name", "Guardian ID"}, accounts, "full_name", "account_id")
	g.Forms = []form{postForm("guardian", "Create guardian account", credentials("Guardian ID")...)}
	g.Text = "Guardians sign in at /guardian.html with their Guardian ID."
	data := s.list("guardian-links")
	t := table("Linked students", []string{"Guardian", "Student", "Class", "Section", "Action"}, data, "guardian_name", "student_name", "class_name", "section_name")
	t.Forms = []form{postForm("guardian-link", "Link student", choices("guardian_id", "Guardian", accounts, "full_name", "account_id"),
		choices("student_id", "Student", s.list("students"), "full_name", "registration_number"))}
	for i, item := range data {
		t.Rows[i].Forms = []form{postForm("guardian-unlink", "Unlink", hidden("guardian_id", item.value("guardian_id")), hidden("student_id", item.value("student_id")))}
	}
	s.add(g, t)
}

func (s screen) fees(prefix string, cashier bool) {
	data := s.list(prefix + "fees")
	receipts := []record(nil)
	if prefix == "" {
		receipts = s.list("receipts")
	}
	t := section{Title: "Fee invoices", Headings: []string{"ID", "Student", "Fee", "Due date", "Fine", "Paid", "Balance"}}
	var open []option
	for _, item := range data {
		due := balance(item)
		t.Rows = append(t.Rows, row{Cells: append(columns(item, "id", "full_name", "title", "due_date"), money(number(item.value("fine"))),
			money(number(item.value("principal_paid"))+number(item.value("fine_paid"))), money(due))})
		if due > 0 {
			open = append(open, option{item.id(), item.value("full_name") + " / " + item.value("title") + " / " + money(due)})
		}
	}
	if cashier {
		t.Forms = []form{postForm("fee", "Issue fee invoice", choices("student_id", "Student", s.list("students"), "full_name", "registration_number"),
			input("title", "Fee title", "text"), input("due_date", "Due date", "date"), input("amount", "Amount (BDT)", "text"))}
		if len(open) > 0 {
			t.Forms = append(t.Forms, postForm("cash", "Record cash payment", options("invoice_id", "Invoice", open...),
				input("amount", "Cash received (BDT)", "text"), hidden("request_key", randomKey())))
		}
	}
	s.add(t)
	if prefix == "" {
		t := section{Title: "Cash receipts", Headings: []string{"Receipt", "Invoice", "Student", "Amount", "Date", "Action"}}
		for _, item := range receipts {
			t.Rows = append(t.Rows, row{Cells: append(columns(item, "id", "invoice_id", "full_name"), money(number(item.value("amount"))), item.value("created_at")),
				Links: []link{{"Download receipt PDF", "/export?kind=receipt&id=" + item.id()}}})
		}
		s.add(t)
	}
}
