package main

import "strconv"

func (s screen) teacher() {
	s.page.Title = "Teacher dashboard"
	s.navigation(link{"Allocations", "overview"}, link{"Attendance", "attendance"}, link{"Notes", "notes"},
		link{"Assessments", "assessments"}, link{"Homework", "homework"}, link{"Report marks", "marks"})
	switch s.page.View {
	case "overview":
		s.add(table("My assigned classes and subjects", []string{"Class", "Section", "Subject"}, s.list("teacher/allocations"), "class_name", "section_name", "subject_name"))
	case "attendance":
		s.teacherAttendance()
	case "notes":
		s.notes(true, false)
	case "assessments":
		s.teacherTests()
	case "homework":
		s.teacherHomework()
	case "marks":
		s.teacherMarks()
	}
}

func (s screen) teacherTests() {
	tests := s.list("assessments")
	t := table("Assessments", []string{"Assessment", "Subject", "Action"}, tests, "title", "subject_name")
	for i, item := range tests {
		t.Rows[i].Links = []link{{"Review submissions", dashboardURL("assessments", "id", item.id())}}
	}
	n, _ := strconv.Atoi(s.get("questions"))
	if n < 1 || n > 30 {
		n = 3
	}
	t.Forms = []form{filter("assessments", "Set question slots", preset(input("questions", "Number of questions (1–30)", "number"), strconv.Itoa(n)))}
	s.add(t)
	if id := s.id("id"); id != "" {
		data := s.list("assessments/" + id + "/submissions")
		if len(data) == 0 {
			s.add(section{Title: "Submissions", Text: "No submissions yet."})
		}
		for _, item := range data {
			questions := parseRecords(item.value("questions"))
			answers := parseRecords(item.value("answers"))
			r := section{Title: item.value("full_name"), Text: "MCQ score: " + item.value("mcq_score"), Headings: []string{"Question", "Answer", "Points"}}
			maximum := int64(0)
			for i, q := range questions {
				if q["options"] != nil || i >= len(answers) {
					continue
				}
				maximum += number(q.value("points"))
				r.Rows = append(r.Rows, row{Cells: []string{q.value("prompt"), answers[i].value("text"), q.value("points")}})
			}
			if maximum > 0 {
				f := preset(input("written_score", "Written score (0–"+strconv.FormatInt(maximum, 10)+")", "number"), item.value("written_score"))
				r.Forms = []form{postForm("written", "Save score", hidden("id", item.id()), hidden("_detail", id), f)}
			}
			s.add(r)
		}
		return
	}
	fields := []field{allocationsField(s.list("teacher/allocations")), input("title", "Assessment title", "text")}
	for i := 0; i < n; i++ {
		key, label := strconv.Itoa(i), strconv.Itoa(i+1)
		fields = append(fields, optional(input("prompt_"+key, "Question "+label, "textarea")),
			optional(preset(options("type_"+key, "Question "+label+" type", option{"mcq", "Multiple choice"}, option{"written", "Written"}), "mcq")),
			optional(preset(input("points_"+key, "Question "+label+" points", "number"), "1")))
		var choices []option
		for j := 0; j < 4; j++ {
			number := strconv.Itoa(j + 1)
			fields = append(fields, optional(input("option_"+key+"_"+strconv.Itoa(j), "Question "+label+" option "+number, "text")))
			choices = append(choices, option{strconv.Itoa(j), "Option " + number})
		}
		fields = append(fields, optional(options("correct_"+key, "Question "+label+" correct option", choices...)))
	}
	s.add(section{Title: "Publish assessment", Text: "Leave unused question prompts blank. For written questions, leave the options blank.", Forms: []form{postForm("assessment", "Publish assessment", fields...)}})
}

func (s screen) teacherHomework() {
	data := s.list("homework")
	t := table("Homework", []string{"Title", "Subject", "Class / Section", "Deadline (Dhaka)", "Action"}, data, "title", "subject")
	for i, item := range data {
		t.Rows[i].Cells = append(t.Rows[i].Cells, item.value("class_name")+" / "+item.value("section_name"), item.value("due_at"))
		t.Rows[i].Links = []link{{"Review submissions", dashboardURL("homework", "id", item.id())}}
	}
	t.Forms = []form{postForm("homework", "Assign homework", allocationsField(s.list("teacher/allocations")), input("title", "Title", "text"),
		input("instructions", "Instructions", "textarea"), input("due_at", "Deadline (Dhaka)", "datetime-local"))}
	s.add(t)
	if id := s.id("id"); id != "" {
		submissions := s.list("homework/" + id + "/submissions")
		if len(submissions) == 0 {
			s.add(section{Title: "Submissions", Text: "No submissions yet."})
		}
		for _, item := range submissions {
			s.add(section{Title: item.value("full_name"), Text: "Submitted: " + item.value("submitted_at"),
				Links: []link{{"Download " + item.value("file_name"), "/download?kind=homework&id=" + item.id()}},
				Forms: []form{postForm("feedback", "Save feedback", hidden("id", item.id()), hidden("_detail", id),
					preset(input("feedback", "Feedback", "textarea"), item.value("feedback")))}})
		}
	}
}

func (s screen) teacherMarks() {
	id := s.id("allocation_id")
	allocations := s.list("teacher/allocations")
	t := table("Report card marks", []string{"Student", "Class", "Section", "Subject", "Term", "Score", "Maximum"},
		s.list("report-marks"), "full_name", "class_name", "section_name", "subject", "term", "score", "max_score")
	t.Forms = []form{filter("marks", "Load class roster", preset(allocationsField(allocations), id))}
	if id != "" {
		t.Forms = append(t.Forms, postForm("marks", "Publish marks", hidden("allocation_id", id),
			choices("student_id", "Student", s.list("report-roster/"+id), "full_name", "roll_no"), input("term", "Term", "text"),
			input("score", "Score", "number"), preset(input("max_score", "Maximum score", "number"), "100")))
	}
	s.add(t)
}
