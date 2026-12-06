package main

import (
	"encoding/json"
	"net/url"
	"school/backend/models"
	"strconv"
	"strings"
	"time"
)

func (s screen) student() {
	s.page.Title = "Student dashboard"
	s.navigation(link{"Overview", "overview"}, link{"Notifications", "notifications"}, link{"Notes", "notes"}, link{"Results", "results"},
		link{"Attendance", "attendance"}, link{"Routine", "routine"}, link{"Notices", "notices"}, link{"Homework", "homework"},
		link{"My Subjects", "subjects"}, link{"Report card", "report"}, link{"Fees", "fees"}, link{"Profile", "profile"})
	switch s.page.View {
	case "overview":
		today := dhakaNow().Weekday().String()
		var classes []record
		for _, r := range s.list("routine") {
			if dayName(r.value("weekday")) == today {
				classes = append(classes, r)
			}
		}
		classTitle := strconv.Itoa(len(classes)) + " scheduled"
		if len(classes) > 0 {
			classTitle += " · " + classes[0].value("subject") + " at " + classes[0].value("starts_at")
		}
		pending := 0
		for _, r := range s.list("assessments") {
			if r["mcq_score"] == nil {
				pending++
			}
		}
		var due int64
		for _, r := range s.list("fees") {
			due += balance(r)
		}
		notice := "No notices"
		if notices := s.list("notices"); len(notices) > 0 {
			notice = notices[0].value("title")
		}
		s.add(section{Title: "Today's classes", Text: classTitle, Links: []link{{"View routine", dashboardURL("routine")}}},
			section{Title: "Pending assessments", Text: strconv.Itoa(pending), Links: []link{{"View assessments", dashboardURL("results")}}},
			section{Title: "Outstanding fees", Text: money(due), Links: []link{{"View fees", dashboardURL("fees")}}},
			section{Title: "Latest notice", Text: notice, Links: []link{{"View notices", dashboardURL("notices")}}})
	case "notifications":
		data := s.list("student/notifications")
		t := section{Title: "Notifications", Headings: []string{"Item", "Due date", "Action"}}
		kinds := map[string]link{"HOMEWORK": {"Homework due", "homework"}, "FEE": {"Fee due", "fees"}, "RESULT": {"Result published", "report"}}
		for _, item := range data {
			target := kinds[item.value("kind")]
			t.Rows = append(t.Rows, row{Cells: []string{target.Label + " · " + item.value("title"), item.value("event_date")}, Links: []link{{"Open", dashboardURL(target.URL)}}})
		}
		s.add(t)
	case "notes":
		s.notes(false, true)
	case "results":
		s.studentTests()
	case "attendance":
		s.attendanceHistory("")
	case "routine":
		s.add(routineTable(s.list("routine"), false))
	case "notices":
		t := table("Notice board", []string{"Title", "Message", "Date"}, s.list("notices"), "title", "message", "created_at")
		s.add(t)
	case "homework":
		s.homeworkStudent("", true)
	case "subjects":
		s.add(subjectsTable("My Subjects", s.list("student/subjects")))
	case "report":
		s.reportCard("", true)
	case "fees":
		s.fees("", false)
	case "profile":
		p := s.object("student/profile")
		t := table("My profile", []string{"Name", "Registration Number", "Class", "Section", "Roll"}, []record{p}, "full_name", "registration_number", "class_name", "section_name", "roll_no")
		s.add(t, section{Title: "Change password", Forms: []form{postForm("password", "Change password",
			input("current_password", "Current password", "password"), input("new_password", "New password", "password"), input("confirm_password", "Confirm new password", "password"))}})
	}
}

func (s screen) notes(teacher, student bool) {
	path := "notes"
	var filterForm form
	if teacher {
		data := s.list("teacher/allocations")
		field := allocationsField(data)
		field.Value = s.id("allocation_id")
		filterForm = filter("notes", "Filter by allocation", optional(field))
		path = query(path, "allocation_id", field.Value)
		s.add(section{Title: "Upload PDF class note", Text: "PDF files up to 15 MiB.", Forms: []form{postForm("upload-note", "Upload PDF",
			allocationsField(data), input("title", "Title", "text"), input("file", "PDF file", "file"))}})
	} else if student {
		data := s.list("notes")
		var fields []option
		seen := map[string]bool{}
		for _, item := range data {
			id := item.value("subject_id")
			if !seen[id] {
				seen[id] = true
				fields = append(fields, option{id, item.value("subject_name")})
			}
		}
		field := preset(options("subject_id", "Subject", fields...), s.id("subject_id"))
		filterForm = filter("notes", "Filter by subject", optional(field))
		path = query(path, "subject_id", field.Value)
	}
	data := s.list(path)
	t := table("Class notes", []string{"Title", "Class", "Section", "Subject", "File", "Action"}, data, "title", "class_name", "section_name", "subject_name", "file_name")
	if filterForm.Action != "" {
		t.Forms = []form{filterForm}
	}
	for i, item := range data {
		t.Rows[i].Links = []link{{"Download PDF", "/download?kind=note&id=" + item.id()}}
	}
	s.add(t)
}

func (s screen) attendanceHistory(prefix string) {
	path := prefix + "attendance"
	if prefix == "" {
		path = "student/attendance"
	}
	data := s.list(path)
	t := table("Attendance history", []string{"Date", "Subject", "Class", "Section", "Teacher", "Status"}, data, "school_date", "subject", "class_name", "section_name", "teacher", "status")
	completed, attended := 0, 0
	for _, r := range data {
		if number(r.value("completed_session")) == 0 {
			continue
		}
		completed++
		if r.value("status") != models.Absent {
			attended++
		}
	}
	if completed > 0 {
		t.Text = strconv.FormatFloat(float64(attended)*100/float64(completed), 'f', 1, 64) + "% across " + strconv.Itoa(completed) + " completed sessions."
	}
	s.add(t)
}

func (s screen) homeworkStudent(prefix string, editable bool) {
	data := s.list(prefix + "homework")
	if len(data) == 0 {
		s.add(section{Title: "Homework", Text: "No homework assigned."})
		return
	}
	for _, item := range data {
		t := section{Title: item.value("title") + " · " + item.value("subject"),
			Text: item.value("instructions") + "\nDeadline: " + strings.Replace(item.value("due_at"), "T", " ", 1) + " (Dhaka)"}
		if id := item.value("submission_id"); id != "" {
			t.Text += "\nSubmitted"
			if feedback := item.value("feedback"); feedback != "" {
				t.Text += "\nFeedback: " + feedback
			} else {
				t.Text += " · Feedback pending"
			}
			if editable {
				t.Links = []link{{"Download submission", "/download?kind=homework&id=" + id}}
			}
		} else if due, err := time.ParseInLocation("2006-01-02T15:04", item.value("due_at"), dhakaNow().Location()); err != nil || due.Before(dhakaNow()) {
			t.Text += "\nDeadline passed."
		} else if editable {
			t.Forms = []form{postForm("upload-homework", "Submit file", hidden("id", item.id()), input("file", "Submission file (up to 4 MiB)", "file"))}
		} else {
			t.Text += "\nPending"
		}
		s.add(t)
	}
}

func (s screen) reportCard(prefix string, pdf bool) {
	path := prefix + "results"
	if prefix == "" {
		path = "report-marks"
	}
	data := s.list(path)
	term := s.get("term")
	if term == "" && len(data) > 0 {
		term = data[0].value("term")
	}
	var entries []record
	var terms []option
	seen := map[string]bool{}
	for _, item := range data {
		name := item.value("term")
		if !seen[name] {
			seen[name] = true
			terms = append(terms, option{name, name})
		}
		if name == term {
			entries = append(entries, item)
		}
	}
	t := table("Report card", []string{"Subject", "Class", "Section", "Score", "Maximum"}, entries, "subject", "class_name", "section_name", "score", "max_score")
	if len(terms) > 0 {
		fields := []field{preset(options("term", "Term", terms...), term)}
		if prefix != "" {
			fields = append(fields, hidden("id", s.id("id")))
		}
		t.Forms = []form{filter(s.page.View, "Show term", fields...)}
	}
	if pdf && len(entries) > 0 {
		t.Links = []link{{"Download report PDF", "/export?" + url.Values{"kind": {"report"}, "term": {term}}.Encode()}}
	}
	s.add(t)
}

func (s screen) studentTests() {
	data := s.list("assessments")
	t := table("Assessments and results", []string{"Title", "Subject", "MCQ score", "Written score", "Action"}, data, "title", "subject_name", "mcq_score", "written_score")
	detail := s.id("id")
	for i, item := range data {
		if item["mcq_score"] == nil {
			t.Rows[i].Links = []link{{"Open assessment", dashboardURL("results", "id", item.id())}}
		}
		if item.id() == detail && item["mcq_score"] != nil {
			detail = ""
		}
	}
	s.add(t)
	if detail == "" {
		return
	}
	questions := s.list("assessments/" + detail)
	if len(questions) == 0 {
		return
	}
	fields := []field{hidden("id", detail), hidden("_detail", detail)}
	for i, q := range questions {
		label := strconv.Itoa(i+1) + ". " + q.value("prompt") + " (" + q.value("points") + " points)"
		name := "answer_" + strconv.Itoa(i)
		if values, ok := q["options"].([]any); ok && len(values) > 0 {
			var choices []option
			for j, v := range values {
				choices = append(choices, option{strconv.Itoa(j), val(v)})
			}
			fields = append(fields, options(name, label, choices...))
		} else {
			fields = append(fields, input(name, label, "textarea"))
		}
	}
	s.add(section{Title: "Answer assessment", Forms: []form{postForm("answers", "Submit answers", fields...)}})
}

func (s screen) guardian() {
	s.page.Title = "Guardian dashboard"
	s.navigation(link{"My children", "children"})
	data := s.list("guardian/children")
	if len(data) == 0 {
		s.add(section{Title: "My children", Text: "No students linked to this account."})
		return
	}
	id := s.id("id")
	if id == "" {
		id = data[0].value("student_id")
	}
	chooser := preset(choicesBy("id", "Student", data, "student_id", "student_name", "class_name", "section_name"), id)
	s.add(section{Title: "My children", Forms: []form{filter("children", "View student", chooser)}})
	prefix := "guardian/children/" + id + "/"
	s.attendanceHistory(prefix)
	s.reportCard(prefix, false)
	s.homeworkStudent(prefix, false)
	s.fees(prefix, false)
}

func parseRecords(value string) []record {
	var items []record
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.UseNumber()
	if decoder.Decode(&items) != nil {
		return nil
	}
	return items
}
