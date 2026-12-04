package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/go-pdf/fpdf"
	"school/backend/models"
)

//go:embed fonts/NotoSans-Regular.ttf
var latinFont []byte

//go:embed fonts/NotoSansBengali-Regular.ttf
var bengaliFont []byte

func reportQuery(values url.Values) string {
	q := url.Values{}
	for _, key := range []string{"from", "to", "class_id"} {
		if v := values.Get(key); v != "" {
			q.Set(key, v)
		}
	}
	return q.Encode()
}

func reportTable(kind string, data []record) section {
	if kind == "cash" {
		t := table("Daily cash collection", []string{"Date", "Receipts", "Amount (BDT)"}, data, "received_on", "receipt_count", "total_poisha")
		for i, r := range data {
			n := number(r.value("total_poisha"))
			t.Rows[i].Cells[2] = fmt.Sprintf("%d.%02d", n/100, n%100)
		}
		return t
	}
	return table("Attendance report", []string{"Date", "Class", "Section", "Subject", "Student", "Roll", "Status"}, data,
		"school_date", "class_name", "section_name", "subject", "full_name", "roll_no", "status")
}

func (s screen) reports() {
	kind := s.get("kind")
	from, to := s.get("from"), s.get("to")
	today := dhakaNow().Format(time.DateOnly)
	if from == "" {
		from = today
	}
	if to == "" {
		to = today
	}
	t := section{Title: "Admin reports"}
	t.Forms = []form{filter("reports", "Run report", preset(options("kind", "Report", option{"attendance", "Attendance"}, option{"cash", "Daily cash collection"}), kind),
		preset(optional(choices("class_id", "Class (blank for all)", s.list("classes"), "name")), s.id("class_id")),
		preset(input("from", "From", "date"), from), preset(input("to", "To", "date"), to))}
	s.add(t)
	if kind != "attendance" && kind != "cash" {
		return
	}
	q := reportQuery(s.r.URL.Query())
	report := reportTable(kind, s.list("admin/reports/"+kind+"?"+q))
	if s.page.Error == "" {
		report.Links = []link{{"Download CSV", "/export?kind=" + kind + "&" + q}}
	}
	s.add(report)
}

func (ui UI) export(w http.ResponseWriter, r *http.Request) {
	user, err := ui.user(r)
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind == "cash" || kind == "attendance" {
		if !isAdmin(user.Role) {
			http.Error(w, "Access denied", 403)
			return
		}
		var data []record
		if err := ui.call(r, http.MethodGet, "/api/admin/reports/"+kind+"?"+reportQuery(r.URL.Query()), nil, &data); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		t := reportTable(kind, data)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+kind+`.csv"`)
		w.Header().Set("Cache-Control", "private, no-store")
		fmt.Fprint(w, "\uFEFF")
		writer := csv.NewWriter(w)
		writer.UseCRLF = true
		writer.Write(t.Headings)
		for _, row := range t.Rows {
			for i, value := range row.Cells {
				if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
					strings.HasPrefix(value, "＝") || strings.HasPrefix(value, "＋") || strings.HasPrefix(value, "－") || strings.HasPrefix(value, "＠") ||
					startsFormula(strings.TrimSpace(value)) {
					row.Cells[i] = "'" + value
				}
			}
			writer.Write(row.Cells)
		}
		writer.Flush()
		return
	}
	switch kind {
	case "receipt":
		var data []record
		if err := ui.call(r, http.MethodGet, "/api/receipts", nil, &data); err != nil {
			http.Error(w, "Access denied", 403)
			return
		}
		for _, item := range data {
			if item.id() != r.URL.Query().Get("id") {
				continue
			}
			pdf(w, "receipt-"+item.id()+".pdf", "Cash receipt", []string{
				"Receipt #" + item.id(), "Invoice #" + item.value("invoice_id") + " — " + item.value("title"),
				"Student: " + item.value("full_name"), "Paid: " + money(number(item.value("amount"))), "Date: " + item.value("created_at")})
			return
		}
	case "report":
		if user.Role != models.Student {
			http.Error(w, "Access denied", 403)
			return
		}
		var data []record
		if err := ui.call(r, http.MethodGet, "/api/report-marks", nil, &data); err != nil {
			http.Error(w, "Unable to load report marks", 500)
			return
		}
		term := r.URL.Query().Get("term")
		lines := []string{"Student: " + user.FullName, "Term: " + term}
		for _, item := range data {
			if item.value("term") == term {
				lines = append(lines, item.value("subject")+" · "+item.value("class_name")+" / "+item.value("section_name")+" · "+item.value("score")+" / "+item.value("max_score"))
			}
		}
		if len(lines) > 2 {
			pdf(w, "report-card.pdf", "Report card", lines)
			return
		}
	}
	http.NotFound(w, r)
}

func startsFormula(s string) bool { return len(s) > 0 && strings.ContainsRune("=+-@", rune(s[0])) }

func pdf(w http.ResponseWriter, filename, title string, lines []string) {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.AddUTF8FontFromBytes("NotoSans", "", latinFont)
	doc.AddUTF8FontFromBytes("NotoBengali", "", bengaliFont)
	doc.SetMargins(18, 16, 18)
	doc.SetAutoPageBreak(true, 18)
	doc.SetTitle(title, true)
	doc.AddPage()
	doc.SetFont("NotoSans", "", 20)
	doc.MultiCell(0, 11, "School Management — "+title, "", "L", false)
	doc.Ln(3)
	for _, line := range lines {
		font := "NotoSans"
		for _, ch := range line {
			if unicode.Is(unicode.Bengali, ch) {
				font = "NotoBengali"
				break
			}
		}
		doc.SetFont(font, "", 12)
		doc.MultiCell(0, 8, line, "", "L", false)
	}
	var output bytes.Buffer
	if err := doc.Output(&output); err != nil {
		http.Error(w, "Unable to generate PDF", 500)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	output.WriteTo(w)
}
