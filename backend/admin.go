package main

import (
	"net/url"
	"strconv"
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
func credentials() []field {
	return []field{input("full_name", "Full name", "text"), input("email", "Email", "email"), input("password", "Password", "password")}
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
	nav := []link{{"Academic setup", "academic"}, {"Accounts", "accounts"}, {"Allocations", "allocations"}, {"Routine", "routine"}, {"Notices", "notices"},
		{"Face enrollment", "faces"}, {"Cash counter", "fees"}, {"Academic years", "years"}, {"Guardians", "guardians"}, {"Reports", "reports"}, {"Notes", "notes"}}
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
	case "accounts":
		teachers := s.list("teachers")
		t := table("Teachers", []string{"Name", "Email"}, teachers, "full_name", "email")
		t.Forms = []form{postForm("teacher", "Create teacher", credentials()...)}
		students := s.list("students")
		p := table("Student accounts", []string{"Name", "Email"}, students, "full_name", "email")
		class := s.id("class_id")
		classes := s.list("classes")
		groups := s.list(query("sections", "class_id", class))
		p.Forms = []form{filter("accounts", "Load class sections", choices("class_id", "Class", classes, "name"))}
		if class != "" {
			p.Forms = append(p.Forms, postForm("student", "Create and enroll student", append(credentials(), hidden("class_id", class), sectionField(groups), input("roll_no", "Roll number", "text"))...))
		}
		enrolled := s.list("enrollments")
		s.add(t, p, table("Enrollments", []string{"Student", "Class", "Section", "Roll"}, enrolled, "full_name", "class_name", "section_name", "roll_no"))
		if s.page.User.Role == models.SuperAdmin {
			admins := table("Assistant admins", []string{"Name", "Email"}, s.list("admin/users?role=ADMIN"), "full_name", "email")
			admins.Forms = []form{postForm("admin", "Create assistant admin", credentials()...)}
			s.add(admins)
		}
	case "allocations":
		class := s.id("class_id")
		items := s.list("allocations")
		t := table("Teacher allocations", []string{"Teacher", "Class", "Section", "Subject"}, items, "teacher_name", "class_name", "section_name", "subject_name")
		t.Forms = []form{filter("allocations", "Load class sections", choices("class_id", "Class", s.list("classes"), "name"))}
		if class != "" {
			t.Forms = append(t.Forms, postForm("allocation", "Assign teacher", hidden("class_id", class),
				sectionField(s.list(query("sections", "class_id", class))), choices("teacher_id", "Teacher", s.list("teachers"), "full_name"),
				choices("subject_id", "Subject", s.list("subjects"), "name")))
		}
		s.add(t)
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
			choices("student_id", "Student", s.list("students"), "full_name", "email"), choices("from_year_id", "From year", items, "name"),
			choices("to_year_id", "To year", items, "name"), sectionField(s.list(query("sections", "class_id", class))), input("roll_no", "New roll", "text")))
	}
	s.add(t, p)
}

func (s screen) manageGuardians() {
	accounts := s.list("guardians")
	g := table("Guardian accounts", []string{"Name", "Email"}, accounts, "full_name", "email")
	g.Forms = []form{postForm("guardian", "Create guardian account", credentials()...)}
	data := s.list("guardian-links")
	t := table("Linked students", []string{"Guardian", "Student", "Class", "Section", "Action"}, data, "guardian_name", "student_name", "class_name", "section_name")
	t.Forms = []form{postForm("guardian-link", "Link student", choices("guardian_id", "Guardian", accounts, "full_name", "email"),
		choices("student_id", "Student", s.list("students"), "full_name", "email"))}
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
		t.Forms = []form{postForm("fee", "Issue fee invoice", choices("student_id", "Student", s.list("students"), "full_name", "email"),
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
