package main

import (
	"net/http"
	"net/url"
	"sort"
	"strings"

	"school/backend/models"
)

const admissionRecordsPath = "admin/students/admissions"

func admissionStatusLabel(status string) string {
	switch status {
	case models.AdmissionApproved:
		return "Approved"
	case models.AdmissionRejected:
		return "Rejected"
	default:
		return "Pending"
	}
}

func (s screen) admissions() {
	s.page.Title = "Student admissions"
	filters := admissionFilters(s.r)
	action := s.r.PathValue("action")
	id := s.id("id")
	if action == "edit-admission" {
		id = s.r.FormValue("id")
	}
	var classes []record
	for _, class := range s.list("classes") {
		if models.AdmissionGrade(class.value("name")) != 0 {
			classes = append(classes, class)
		}
	}
	sort.SliceStable(classes, func(i, j int) bool {
		return models.AdmissionGrade(classes[i].value("name")) < models.AdmissionGrade(classes[j].value("name"))
	})
	s.admissionRecords(classes, filters)
	s.admissionForm(id, classes, filters)
}

func admissionFilters(r *http.Request) url.Values {
	values, prefix := r.URL.Query(), ""
	if r.Method == http.MethodPost {
		values, prefix = r.PostForm, "_filter_"
	}
	filters := url.Values{}
	if status := values.Get(prefix + "status"); models.ValidAdmissionStatus(status) {
		filters.Set("status", status)
	}
	if classID := values.Get(prefix + "class_id"); positiveID(classID) {
		filters.Set("class_id", classID)
	}
	if section := values.Get(prefix + "section"); models.ValidAdmissionSection(section) {
		filters.Set("section", section)
	}
	return filters
}

func admissionFilterContext(filters url.Values, prefix string) []field {
	fields := make([]field, 0, 3)
	for _, name := range []string{"status", "class_id", "section"} {
		if value := filters.Get(name); value != "" {
			fields = append(fields, hidden(prefix+name, value))
		}
	}
	return fields
}

func (s screen) admissionRecords(classes []record, filters url.Values) {
	path := admissionRecordsPath
	if len(filters) > 0 {
		path += "?" + filters.Encode()
	}
	students := s.list(path)
	t := table("Admission records", []string{"Student", "Registration Number", "Class", "Section", "Status", "Action"},
		students, "full_name", "registration_number", "admission_class_name", "section_name")
	t.EmptyText = "No admissions have been submitted. Use the School Admission Form below to add one."
	if len(filters) > 0 {
		t.EmptyText = "No admissions match these filters."
	}
	statuses := options("status", "Status", option{models.AdmissionPending, "Pending"}, option{models.AdmissionApproved, "Approved"}, option{models.AdmissionRejected, "Rejected"})
	sections := options("section", "Section", option{"A", "A"}, option{"B", "B"}, option{"C", "C"})
	var filterClasses []record
	for _, class := range classes {
		if models.AdmissionGrade(class.value("name")) <= 9 {
			filterClasses = append(filterClasses, class)
		}
	}
	t.Forms = []form{filter("admissions", "Apply filters",
		preset(optional(statuses), filters.Get("status")),
		preset(optional(choices("class_id", "Class", filterClasses, "name")), filters.Get("class_id")),
		preset(optional(sections), filters.Get("section")))}
	for i, student := range students {
		row := &t.Rows[i]
		if row.Cells[2] == "" {
			if grade := student.value("admission_class"); grade != "" {
				row.Cells[2] = "Class " + grade
			} else {
				row.Cells[2] = student.value("current_class_name")
			}
		}
		status := student.value("admission_status")
		row.Status = admissionStatusLabel(status)
		row.Links = []link{{"Edit admission", dashboardURL("admissions", "id", student.id())}}
		if student.value("admission_class") != "" {
			for _, decision := range []option{{models.AdmissionApproved, "Approve"}, {models.AdmissionRejected, "Reject"}} {
				if status != decision.Value {
					fields := append(admissionFilterContext(filters, "_filter_"), hidden("id", student.id()), hidden("admission_status", decision.Value))
					row.Forms = append(row.Forms, postForm("admission-status", decision.Label, fields...))
				}
			}
		}
	}
	s.add(t)
}

func (s screen) admissionForm(id string, classes []record, filters url.Values) {
	item := record{}
	if id != "" {
		item = s.object(admissionRecordsPath + "/" + id)
		if item == nil {
			return
		}
	}
	if s.r.Method == http.MethodPost {
		for _, name := range strings.Fields(admissionFields) {
			if name != "password" && name != "confirm_password" {
				item[name] = s.r.PostForm.Get(name)
			}
		}
	}
	if item.value("academic_session") == "" {
		item["academic_session"] = models.DefaultAdmissionSession
	}
	item["academic_group"] = models.AdmissionGroupLabel(item.value("academic_group"))
	classID := s.id("admission_class_id")
	if classID == "" {
		classID = item.value("class_id")
	}
	var className string
	for _, class := range classes {
		if class.id() == classID {
			className = class.value("name")
			break
		}
	}
	mode := admissionFilterContext(filters, "")
	if id != "" {
		mode = append(mode, hidden("id", id))
	}
	classChoice := preset(choices("admission_class_id", "Select Admission Class *", classes, "name"), classID)
	classSelector := filter("admissions", "Load Sections", append(mode, classChoice)...)
	const admissionFormID = "school-admission-form"
	classSelector.Action += "#" + admissionFormID
	admission := section{ID: admissionFormID, Title: "School Admission Form", Forms: []form{classSelector}}
	var allowedSections []record
	if className != "" {
		for _, section := range s.list(query("sections", "class_id", classID)) {
			if models.ValidAdmissionSection(section.value("name")) {
				allowedSections = append(allowedSections, section)
			}
		}
		if len(allowedSections) == 0 {
			admission.Text = "Add section A, B, or C for " + className + " in Academic setup."
			admission.Links = []link{{"Academic setup", dashboardURL("academic", "class_id", classID)}}
		}
	}
	sectionID := s.id("admission_section_id")
	if sectionID == "" && classID == item.value("class_id") {
		sectionID = item.value("section_id")
	}
	var sectionName string
	for _, section := range allowedSections {
		if section.id() == sectionID {
			sectionName = section.value("name")
			break
		}
	}
	sectionChoice := preset(choices("admission_section_id", "Section *", allowedSections, "name"), sectionID)
	sectionChoice.Disabled = len(allowedSections) == 0
	sectionSelector := filter("admissions", "Use Section", append(mode, hidden("admission_class_id", classID), sectionChoice)...)
	sectionSelector.Action += "#" + admissionFormID
	sectionSelector.Disabled = sectionChoice.Disabled
	admission.Forms = append(admission.Forms, sectionSelector)
	academic := []field{
		preset(input("", "Admission Class", "display"), className), preset(input("", "Section", "display"), sectionName),
		input("academic_session", "Academic Year *", "text"),
	}
	if models.AdmissionGrade(className) >= 9 {
		academic = append(academic, options("academic_group", "Group *", option{models.GroupScience, "Science"},
			option{"Humanities", "Humanities"}, option{"Business Studies", "Business Studies"}))
	}
	academic = append(academic, optional(input("previous_school_name", "Previous School Name", "text")))
	blood := []option{}
	for _, group := range []string{"A+", "A-", "B+", "B-", "O+", "O-", "AB+", "AB-"} {
		blood = append(blood, option{group, group})
	}
	login := []field{input("registration_number", "Registration Number *", "text"), input("password", "Password *", "password")}
	f := postForm("admission", "Submit Admission", hidden("class_id", classID), hidden("section_id", sectionID))
	f.Fields = append(f.Fields, admissionFilterContext(filters, "_filter_")...)
	f.Disabled = sectionName == ""
	if id != "" {
		f.Action, f.Label = "/form/edit-admission", "Save Changes"
		f.Fields = append(f.Fields, hidden("id", id), hidden("admission_status", item.value("admission_status")), hidden("roll_no", item.value("roll_no")))
		login[1] = optional(input("password", "New Password", "password"))
	}
	f.Groups = []fieldGroup{
		{"Student Information", []field{input("full_name", "Student Name *", "text"), input("date_of_birth", "Date of Birth *", "date"),
			options("gender", "Gender *", option{"Male", "Male"}, option{"Female", "Female"}, option{"Other", "Other"}),
			optional(options("blood_group", "Blood Group", blood...)), optional(input("birth_registration_number", "Birth Registration Number", "text"))}},
		{"Academic Information", academic},
		{"Guardian Information", []field{input("father_name", "Father's Name *", "text"), input("mother_name", "Mother's Name *", "text"),
			optional(input("father_mobile", "Father's Mobile", "tel")), optional(input("mother_mobile", "Mother's Mobile", "tel")),
			optional(input("guardian_name", "Guardian Name", "text"))}},
		{"Address Information", []field{optional(input("present_address", "Present Address", "textarea")), optional(input("permanent_address", "Permanent Address", "textarea"))}},
		{"Login Account (Admin Only)", login},
	}
	for _, group := range f.Groups {
		for i := range group.Fields {
			field := &group.Fields[i]
			if field.Name != "" && field.Type != "password" {
				field.Value = item.value(field.Name)
			}
		}
	}
	if admission.Text == "" && sectionName == "" {
		admission.Text = "Choose a class and section to enable the form."
	}
	admission.Forms = append(admission.Forms, f)
	s.add(admission)
}
