// school office: summary, students, marks, notices, messages

const BLOOD = ["A+", "A-", "B+", "B-", "O+", "O-", "AB+", "AB-"];
let exams = [];

function failed(err) {
  if (err.status === 401) location.replace("login.html");
  else flash(err.message, false);
}

api("/me")
  .then((me) => { $("#who").textContent = me.username; return api("/exams"); })
  .then((list) => { exams = list; openTab(location.hash.slice(1)); })
  .catch(() => location.replace("login.html"));

$("#logout").addEventListener("click", async () => {
  await api("/logout", { method: "POST" }).catch(() => {});
  location.href = "login.html";
});

// ----- tabs -----
const TABS = { summary: loadSummary, students: loadStudents, notices: loadNotices, messages: loadMessages };
function openTab(name) {
  if (!TABS[name]) name = "summary";
  $$(".tab").forEach((t) => (t.hidden = t.id !== "tab-" + name));
  $$(".tabsbar a").forEach((a) => a.classList.toggle("on", a.dataset.tab === name));
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
  TABS[name]();
}
$$(".tabsbar a").forEach((a) => a.addEventListener("click", (e) => {
  e.preventDefault();
  openTab(a.dataset.tab);
}));

// ----- summary -----
async function loadSummary() {
  let d;
  try { d = await api("/dashboard"); } catch (err) { return failed(err); }

  $("#summaryLine").innerHTML =
    `<b>${d.students}</b> students, <b>${d.teachers}</b> teachers. ` +
    `Average GPA in the last exam was <b>${d.avg_gpa.toFixed(2)}</b> and <b>${d.pass_rate}%</b> passed.`;
  $("#examName").textContent = exams[0] ? `${exams[0].name}, ${exams[0].held}` : "";

  $("#classBars").innerHTML = d.classes.map((c) => `
    <tr data-class="${c.class}" class="click" title="Show class ${c.class} students">
      <th>Class ${c.class}</th>
      <td><div class="meter"><span style="width:${(c.avg_gpa / 5) * 100}%"></span></div></td>
      <td class="n">${c.avg_gpa.toFixed(2)}</td>
    </tr>`).join("");

  const most = Math.max(1, ...Object.values(d.grades));
  $("#gradeBars").innerHTML = ["A+", "A", "A-", "B", "C", "D", "F"].map((g) => {
    const n = d.grades[g] || 0;
    return `<tr><th>${gradeTag(g)}</th><td><div class="meter ${g === "F" ? "red" : ""}"><span style="width:${(n / most) * 100}%"></span></div></td><td class="n">${n}</td></tr>`;
  }).join("");

  $("#classTable").innerHTML = `<thead><tr><th>Class</th><th>Students</th><th>Sections</th><th>Avg. GPA</th><th></th></tr></thead><tbody>` +
    d.classes.map((c) => `<tr><td>Class ${c.class}</td><td>${c.students}</td><td>2</td><td>${c.avg_gpa.toFixed(2)}</td><td><a href="#" data-class="${c.class}">View list</a></td></tr>`).join("") +
    `</tbody>`;

  $("#bloodTable").innerHTML = `<thead><tr><th>Group</th><th>Students</th><th>Group</th><th>Students</th></tr></thead><tbody>` +
    [0, 2, 4, 6].map((i) => `<tr>
      <td><b class="blood">${BLOOD[i]}</b></td><td>${d.blood_groups[BLOOD[i]] || 0}</td>
      <td><b class="blood">${BLOOD[i + 1]}</b></td><td>${d.blood_groups[BLOOD[i + 1]] || 0}</td></tr>`).join("") +
    `</tbody>`;

  $$("#tab-summary [data-class]").forEach((el) => el.addEventListener("click", (e) => {
    e.preventDefault();
    $("#fClass").value = el.dataset.class;
    openTab("students");
  }));

  const waiting = d.admissions + d.messages;
  $("#msgCount").hidden = !waiting;
  $("#msgCount").textContent = waiting;
}

// ----- students -----
async function loadStudents() {
  const q = new URLSearchParams();
  if ($("#fClass").value) q.set("class", $("#fClass").value);
  if ($("#fSection").value) q.set("section", $("#fSection").value);
  if ($("#fSearch").value.trim()) q.set("q", $("#fSearch").value.trim());
  let list;
  try { list = await api("/students?" + q); } catch (err) { return failed(err); }
  $("#count").textContent = `Showing ${list.length} student${list.length === 1 ? "" : "s"}`;
  $("#studentTable tbody").innerHTML = list.length ? list.map((s) => `
    <tr data-roll="${esc(s.roll)}" data-name="${esc(s.name)}" class="click">
      <td class="mono">${esc(s.roll)}</td>
      <td><b>${esc(s.name)}</b></td>
      <td>${s.class} / ${two(s.section)}</td>
      <td>${esc(s.father_name)}</td>
      <td>${esc(s.mother_name)}</td>
      <td>${s.blood_group ? `<span class="blood">${esc(s.blood_group)}</span>` : "-"}</td>
      <td>${s.gpa.toFixed(2)} ${gradeTag(s.grade)}</td>
      <td class="acts">
        <a href="#" data-do="edit">Edit</a>
        <a href="#" data-do="del" class="del">Delete</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="8" class="muted">No student found.</td></tr>`;
}
$("#fClass").addEventListener("change", loadStudents);
$("#fSection").addEventListener("change", loadStudents);
let typing;
$("#fSearch").addEventListener("input", () => { clearTimeout(typing); typing = setTimeout(loadStudents, 300); });

$("#studentTable tbody").addEventListener("click", async (e) => {
  const tr = e.target.closest("tr[data-roll]");
  if (!tr) return;
  e.preventDefault();
  const act = e.target.closest("[data-do]")?.dataset.do;
  if (act === "del") return removeStudent(tr.dataset.roll, tr.dataset.name);
  if (act === "edit") {
    try { editStudent((await api("/students/" + tr.dataset.roll)).student); } catch (err) { failed(err); }
    return;
  }
  showProfile(tr.dataset.roll);
});

async function removeStudent(roll, name) {
  if (!confirm(`Delete ${name} (${roll})? Their marks will be deleted too.`)) return;
  try {
    await api("/students/" + roll, { method: "DELETE" });
    flash(name + " deleted");
    closeDlg($("#profileDlg"));
    loadStudents();
  } catch (err) { failed(err); }
}

// ----- one student's profile -----
async function showProfile(roll, examIndex = 0) {
  let d;
  try { d = await api("/students/" + roll); } catch (err) { return failed(err); }
  const s = d.student;
  const draw = (i) => {
    $("#profileBox").innerHTML = `
      <div class="dlg-head">
        <div>
          <h3>${esc(s.name)}</h3>
          <p>Roll ${esc(s.roll)} &middot; Class ${s.class} &middot; Section ${two(s.section)} &middot; Roll in section ${two(s.class_roll)}</p>
        </div>
        <button class="x" type="button" data-close aria-label="Close">&times;</button>
      </div>
      <div class="dlg-body profile">
        <table class="facts">
          <tr><th>Father</th><td>${esc(s.father_name) || "-"}</td></tr>
          <tr><th>Mother</th><td>${esc(s.mother_name) || "-"}</td></tr>
          <tr><th>Date of birth</th><td>${s.date_of_birth ? niceDate(s.date_of_birth) : "-"}</td></tr>
          <tr><th>Blood group</th><td>${s.blood_group ? `<b class="blood">${esc(s.blood_group)}</b>` : "-"}</td></tr>
          <tr><th>Religion</th><td>${esc(s.religion) || "-"}</td></tr>
          <tr><th>Gender</th><td>${esc(s.gender)}</td></tr>
          <tr><th>Mobile</th><td>${esc(s.phone) || "-"}</td></tr>
          <tr><th>Address</th><td>${esc(s.address) || "-"}</td></tr>
        </table>
        <div>
          <div class="print-only print-title">Terasree Kali Narayan Institution, Manikganj<br><small>${esc(s.name)} &middot; Roll ${esc(s.roll)}</small></div>
          ${marksheet(d.results, i)}
        </div>
      </div>
      <div class="dlg-foot">
        <button class="btn small red" type="button" data-p="del">Delete student</button>
        <span style="flex:1"></span>
        <button class="btn small light" type="button" data-p="print">Print</button>
        <button class="btn small light" type="button" data-p="edit">Edit details</button>
        <button class="btn small" type="button" data-p="marks">Enter marks</button>
      </div>`;
    const box = $("#profileBox");
    wireExamLinks(box, draw);
    $('[data-p="del"]', box).onclick = () => removeStudent(s.roll, s.name);
    $('[data-p="print"]', box).onclick = () => window.print();
    $('[data-p="edit"]', box).onclick = () => editStudent(s);
    $('[data-p="marks"]', box).onclick = () => enterMarks(s, d.results, d.subjects, d.results[i]?.exam_id);
  };
  draw(examIndex);
  openDlg($("#profileDlg"));
}

// ----- add / edit -----
$("#addBtn").addEventListener("click", () => editStudent(null));

function options(list, current) {
  return list.map((v) => {
    const [val, text] = Array.isArray(v) ? v : [v, v];
    return `<option value="${esc(val)}"${String(val) === String(current) ? " selected" : ""}>${esc(text)}</option>`;
  }).join("");
}

function editStudent(s) {
  const isNew = !s;
  s = s || { class: $("#fClass").value || 3, section: 1, class_roll: "", gender: "Male", religion: "Islam", blood_group: "" };
  const f = $("#editForm");
  f.innerHTML = `
    <div class="dlg-head">
      <div><h3>${isNew ? "New student" : "Edit " + esc(s.name)}</h3><p>Fields marked * are required</p></div>
      <button class="x" type="button" data-close aria-label="Close">&times;</button>
    </div>
    <div class="dlg-body">
      <label>Full name *<input name="name" value="${esc(s.name)}" required></label>
      <div class="row3">
        <label>Class *<select name="class">${options([3, 4, 5, 6, 7, 8, 9, 10], s.class)}</select></label>
        <label>Section *<select name="section">${options([[1, "01"], [2, "02"]], s.section)}</select></label>
        <label>Roll in section *<input name="class_roll" type="number" min="1" max="99" value="${esc(s.class_roll)}" required></label>
      </div>
      <p class="tiny">Roll number will be: <b class="mono" id="rollShow"></b></p>
      <div class="row2">
        <label>Father's name<input name="father_name" value="${esc(s.father_name)}"></label>
        <label>Mother's name<input name="mother_name" value="${esc(s.mother_name)}"></label>
        <label>Date of birth<input name="date_of_birth" type="date" value="${esc(s.date_of_birth)}"></label>
        <label>Blood group<select name="blood_group"><option value="">Unknown</option>${options(BLOOD, s.blood_group)}</select></label>
        <label>Religion<select name="religion">${options(["Islam", "Hinduism", "Christianity", "Buddhism", "Other"], s.religion)}</select></label>
        <label>Gender<select name="gender">${options(["Male", "Female"], s.gender)}</select></label>
        <label>Guardian's mobile<input name="phone" value="${esc(s.phone)}"></label>
        <label>Address<input name="address" value="${esc(s.address)}"></label>
      </div>
    </div>
    <div class="dlg-foot">
      <button class="btn small light" type="button" data-close>Cancel</button>
      <button class="btn small" type="submit">${isNew ? "Add student" : "Save"}</button>
    </div>`;

  const roll = () => {
    const d = new FormData(f);
    const r = Number(d.get("class_roll"));
    $("#rollShow").textContent = two(d.get("class")) + two(d.get("section")) + (r ? two(r) : "__");
  };
  f.oninput = roll;
  roll();

  f.onsubmit = async (e) => {
    e.preventDefault();
    const d = Object.fromEntries(new FormData(f));
    const body = { ...d, class: +d.class, section: +d.section, class_roll: +d.class_roll };
    try {
      const saved = await api(isNew ? "/students" : "/students/" + s.roll, { method: isNew ? "POST" : "PUT", body });
      closeDlg($("#editDlg"));
      flash(isNew ? `Added ${saved.name}, roll ${saved.roll}` : "Saved");
      loadStudents();
      if (!isNew && $("#profileDlg").classList.contains("show")) showProfile(saved.roll);
    } catch (err) { failed(err); }
  };
  openDlg($("#editDlg"));
}

// ----- marks -----
function enterMarks(s, results, subjects, examId) {
  examId = examId || (exams[0] && exams[0].id);
  const f = $("#marksForm");
  const old = (id) => {
    const r = results.find((x) => x.exam_id === id);
    const m = {};
    (r ? r.subjects : []).forEach((x) => (m[x.subject] = x.obtained));
    return m;
  };
  const draw = (id) => {
    const m = old(id);
    f.innerHTML = `
      <div class="dlg-head">
        <div><h3>Marks: ${esc(s.name)}</h3><p>Roll ${esc(s.roll)}. Each subject is out of 100.</p></div>
        <button class="x" type="button" data-close aria-label="Close">&times;</button>
      </div>
      <div class="dlg-body">
        <label>Exam<select name="exam_id">${exams.map((x) => `<option value="${x.id}"${x.id === id ? " selected" : ""}>${esc(x.name)} (${esc(x.held)})</option>`).join("")}</select></label>
        <table class="plain marks">
          <thead><tr><th>Subject</th><th>Marks</th><th>Grade</th></tr></thead>
          <tbody>
            ${subjects.map((sub) => `
              <tr>
                <td><label for="m-${esc(sub)}">${esc(sub)}</label></td>
                <td><input id="m-${esc(sub)}" data-sub="${esc(sub)}" type="number" min="0" max="100" value="${m[sub] ?? ""}" required></td>
                <td class="g"></td>
              </tr>`).join("")}
          </tbody>
        </table>
      </div>
      <div class="dlg-foot">
        <button class="btn small light" type="button" data-close>Cancel</button>
        <button class="btn small" type="submit">Save marks</button>
      </div>`;
    const grades = () => $$("tr", f).forEach((tr) => {
      const inp = $("input[data-sub]", tr);
      if (inp) $(".g", tr).innerHTML = inp.value === "" ? "" : gradeTag(gradeFor(+inp.value));
    });
    f.oninput = grades;
    grades();
    $("[name=exam_id]", f).onchange = (e) => draw(+e.target.value);
  };
  f.onsubmit = async (e) => {
    e.preventDefault();
    const exam = +$("[name=exam_id]", f).value;
    const marks = {};
    $$("[data-sub]", f).forEach((i) => (marks[i.dataset.sub] = +i.value));
    try {
      await api(`/students/${s.roll}/marks`, { method: "PUT", body: { exam_id: exam, marks } });
      closeDlg($("#marksDlg"));
      flash("Marks saved");
      showProfile(s.roll, Math.max(0, exams.findIndex((x) => x.id === exam)));
      loadStudents();
    } catch (err) { failed(err); }
  };
  draw(examId);
  openDlg($("#marksDlg"));
}

// ----- notices -----
async function loadNotices() {
  let list;
  try { list = await api("/notices"); } catch (err) { return failed(err); }
  $("#noticeList").innerHTML = list.length ? list.map((n) => `
    <div class="nrow">
      <div>
        <small class="muted">${niceDate(n.posted_on)} &middot; ${esc(n.category)}</small>
        <h4>${esc(n.title)} ${n.important ? `<span class="new">Important</span>` : ""}</h4>
        <p>${esc(n.body)}</p>
      </div>
      <a href="#" class="del" data-id="${n.id}">Delete</a>
    </div>`).join("") : `<p class="muted">No notices yet.</p>`;
}
$("#noticeList").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-id]");
  if (!a) return;
  e.preventDefault();
  if (!confirm("Delete this notice?")) return;
  try {
    await api("/notices/" + a.dataset.id, { method: "DELETE" });
    flash("Notice deleted");
    loadNotices();
  } catch (err) { failed(err); }
});
$("#noticeForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/notices", { method: "POST", body: {
      title: d.get("title"), body: d.get("body"), category: d.get("category"), important: d.get("important") === "on",
    } });
    e.target.reset();
    flash("Notice published");
    loadNotices();
  } catch (err) { failed(err); }
});

// ----- messages -----
async function loadMessages() {
  let d;
  try { d = await api("/inbox"); } catch (err) { return failed(err); }
  $("#enquiries").innerHTML = d.admissions.length ? d.admissions.map((a) => `
    <tr>
      <td>${esc(a.created_at)}</td><td><b>${esc(a.student_name)}</b></td><td>${a.class}</td>
      <td>${esc(a.parent_name)}</td><td>${esc(a.phone)}</td><td class="wrap-text">${esc(a.message) || "-"}</td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No enquiry yet.</td></tr>`;
  $("#letters").innerHTML = d.messages.length ? d.messages.map((m) => `
    <div class="letter">
      <p class="muted"><b>${esc(m.name)}</b> &lt;${esc(m.email)}&gt; &middot; ${esc(m.created_at)}</p>
      <h4>${esc(m.subject) || "(no subject)"}</h4>
      <p>${esc(m.message)}</p>
    </div>`).join("") : `<p class="muted">No messages yet.</p>`;
}
