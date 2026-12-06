package main

import (
	"net/url"
	"strings"

	"school/backend/models"
)

func academicGroupField(name string) field {
	return options(name, "Group", option{models.GroupScience, "Science"}, option{models.GroupArts, "Arts"}, option{models.GroupCommerce, "Commerce"})
}

func classGrade(classes []record, classID string) int {
	for _, class := range classes {
		if class.id() == classID {
			return models.AdmissionGrade(class.value("name"))
		}
	}
	return 0
}

func (s screen) subjectsForClass(classID, group string) []record {
	params := url.Values{"class_id": {classID}}
	if group != "" {
		params.Set("group", group)
	}
	return s.list("subjects/by-class?" + params.Encode())
}

func subjectsTable(title string, subjects []record) section {
	t := table(title, []string{"Subject", "Group", "Type"}, subjects, "subject_name", "academic_group", "")
	for i, subject := range subjects {
		if t.Rows[i].Cells[1] == "" {
			t.Rows[i].Cells[1] = "Common"
		}
		t.Rows[i].Cells[2] = "Required"
		if subject["is_optional"] == true {
			t.Rows[i].Cells[2] = "Optional"
		}
	}
	return t
}

func (s screen) manageCurriculum(classID string, classes, subjects []record) {
	selector := filter("academic", "Load class subjects", preset(choices("class_id", "Class", classes, "name"), classID))
	if classID == "" {
		s.add(section{Title: "Class subjects", Forms: []form{selector}})
		return
	}
	items := s.list(query("admin/class-subjects", "class_id", classID))
	t := subjectsTable("Class subjects", items)
	fields := []field{hidden("class_id", classID), hidden("_class_id", classID), choices("subject_id", "Subject", subjects, "name")}
	if classGrade(classes, classID) >= 9 {
		group := academicGroupField("academic_group")
		group.Label = "Group (blank for Common)"
		fields = append(fields, optional(group))
	}
	fields = append(fields, preset(options("is_optional", "Subject type", option{"false", "Required"}, option{"true", "Optional"}), "false"))
	t.Forms = []form{selector, postForm("class-subject", "Add subject to class", fields...)}
	t.Headings = append(t.Headings, "Action")
	for i, item := range items {
		t.Rows[i].Forms = []form{postForm("delete-class-subject", "Remove", hidden("id", item.id()), hidden("_class_id", classID))}
	}
	s.add(t)
}

func (s screen) manageAllocations() {
	classID := s.id("class_id")
	classes := s.list("classes")
	t := table("Teacher allocations", []string{"Teacher", "Class", "Section", "Subject"}, s.list("allocations"), "teacher_name", "class_name", "section_name", "subject_name")
	t.Forms = []form{filter("allocations", "Load class", preset(choices("class_id", "Class", classes, "name"), classID))}
	if classID == "" {
		s.add(t)
		return
	}
	grade := classGrade(classes, classID)
	group := ""
	if grade >= 9 {
		if value := s.get("group"); models.ValidAcademicGroup(value) {
			group = value
		}
		t.Forms = append(t.Forms, filter("allocations", "Load group subjects", hidden("class_id", classID), preset(academicGroupField("group"), group)))
		if group == "" {
			s.add(t)
			return
		}
	}
	subjects := s.subjectsForClass(classID, group)
	if len(subjects) == 0 && (grade == 0 || grade == 10) && len(s.list(query("admin/class-subjects", "class_id", classID))) == 0 {
		for _, subject := range s.list("subjects") {
			subjects = append(subjects, record{"subject_id": subject.id(), "subject_name": subject.value("name")})
		}
	}
	if len(subjects) == 0 {
		t.Text = "Add subjects for this class in Academic setup."
		t.Links = []link{{"Academic setup", dashboardURL("academic", "class_id", classID)}}
		s.add(t)
		return
	}
	teachers := input("teacher_id", "Teacher", "select")
	for _, teacher := range s.list("teachers") {
		assigned, names := teacherSubjectSelection(teacher)
		for _, subject := range subjects {
			if assigned[subject.value("subject_id")] {
				teachers.Options = append(teachers.Options, option{teacher.id(), teacher.value("full_name") + " / " + strings.Join(names, ", ")})
				break
			}
		}
	}
	if len(teachers.Options) == 0 {
		t.Text = "Select these subjects for a teacher in Accounts before assigning the class."
		t.Links = []link{{"Teacher accounts", dashboardURL("accounts")}}
	}
	t.Forms = append(t.Forms, postForm("allocation", "Assign teacher", hidden("class_id", classID), hidden("academic_group", group),
		sectionField(s.list(query("sections", "class_id", classID))), choicesBy("subject_id", "Subject", subjects, "subject_id", "subject_name"), teachers))
	s.add(t)
}
