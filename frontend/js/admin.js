// school office & admin management portal

const BLOOD = ["A+", "A-", "B+", "B-", "O+", "O-", "AB+", "AB-"];
let exams = [];
let refSessions = [];
let refClasses = [];
let refSubjects = [];
let refTeachers = [];

function failed(err) {
  if (err.status === 401) location.replace("login.html?as=admin");
  else flash(err.message, false);
}

async function loadRefs() {
  const [ses, cls, subs, tchs] = await Promise.all([
    api("/admin/sessions"),
    api("/admin/classes"),
    api("/admin/subjects"),
    api("/admin/teachers"),
  ]);
  refSessions = ses;
  refClasses = cls;
  refSubjects = subs;
  refTeachers = tchs;
  const activeSes = refSessions.find((s) => s.is_active) || refSessions[0];
  $("#activeSessionLabel").textContent = activeSes ? `Session: ${activeSes.name}` : "No session";
  populateRefSelects();
}

function activeSessionId() {
  const a = refSessions.find((s) => s.is_active) || refSessions[0];
  return a ? a.id : "";
}

function fillSelect(sel, items, { emptyLabel = null, valueKey = "id", labelFn = (x) => x.name, keepValue = true } = {}) {
  if (!sel) return;
  const prev = keepValue ? sel.value : "";
  let html = emptyLabel !== null ? `<option value="">${esc(emptyLabel)}</option>` : "";
  html += items.map((x) => `<option value="${esc(x[valueKey])}">${esc(labelFn(x))}</option>`).join("");
  sel.innerHTML = html;
  if (prev && [...sel.options].some((o) => o.value === prev)) sel.value = prev;
}

function sectionsForClassId(classId) {
  const c = refClasses.find((x) => String(x.id) === String(classId));
  return c ? (c.sections || []) : [];
}

function bindClassSectionCascade(classSel, sectionSel, emptySectionLabel = "All sections", useClassCode = false) {
  if (!classSel || !sectionSel) return;
  const update = () => {
    const val = classSel.value;
    let secs = [];
    if (val) {
      const c = useClassCode
        ? refClasses.find((x) => String(x.code) === String(val))
        : refClasses.find((x) => String(x.id) === String(val));
      secs = c ? (c.sections || []) : [];
    } else {
      secs = refClasses.flatMap((c) => (c.sections || []).map((s) => ({ ...s, label: `${c.name} - ${s.name}` })));
    }
    const prev = sectionSel.value;
    let html = emptySectionLabel !== null ? `<option value="">${esc(emptySectionLabel)}</option>` : "";
    html += secs.map((s) => `<option value="${useClassCode ? esc(s.code) : esc(s.id)}">${esc(s.label || s.name)}</option>`).join("");
    sectionSel.innerHTML = html;
    if (prev && [...sectionSel.options].some((o) => o.value === prev)) sectionSel.value = prev;
  };
  classSel.addEventListener("change", update);
  update();
}

function populateRefSelects() {
  const actId = activeSessionId();

  // Students filter
  fillSelect($("#fSession"), refSessions, { emptyLabel: "All sessions" });
  if (!$("#fSession").value && actId) $("#fSession").value = String(actId);
  fillSelect($("#fClass"), refClasses, { emptyLabel: "All", valueKey: "code", labelFn: (c) => c.name });
  bindClassSectionCascade($("#fClass"), $("#fSection"), "All sections", true);

  // Sections tab
  fillSelect($("#secClassSelect"), refClasses);
  fillSelect($("#secFilterClass"), refClasses, { emptyLabel: "All classes" });

  // Teacher assignments tab
  fillSelect($("#asSession"), refSessions);
  if (actId) $("#asSession").value = String(actId);
  fillSelect($("#asTeacher"), refTeachers, { labelFn: (t) => `${t.teacher_code} - ${t.name}` });
  fillSelect($("#asClass"), refClasses);
  bindClassSectionCascade($("#asClass"), $("#asSection"), null, false);
  fillSelect($("#asSubject"), refSubjects);

  fillSelect($("#afTeacher"), refTeachers, { emptyLabel: "All teachers", labelFn: (t) => `${t.teacher_code} - ${t.name}` });
  fillSelect($("#afSession"), refSessions, { emptyLabel: "All sessions" });
  fillSelect($("#afClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#afClass"), $("#afSection"), "All sections", false);

  fillSelect($("#scSession"), refSessions);
  if (actId) $("#scSession").value = String(actId);
  fillSelect($("#scSubject"), refSubjects);
  fillSelect($("#scfSession"), refSessions, { emptyLabel: "All sessions" });
  if (actId) $("#scfSession").value = String(actId);
  fillSelect($("#scfClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#scfClass"), $("#scfSection"), "All sections", false);
  fillSelect($("#scfSubject"), refSubjects, { emptyLabel: "All courses" });

  // Attendance tab
  fillSelect($("#attSession"), refSessions);
  if (actId) $("#attSession").value = String(actId);
  fillSelect($("#attClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#attClass"), $("#attSection"), "All sections", false);

  // Biometrics / Face Recognition tab
  fillSelect($("#bioSession"), refSessions);
  if (actId) $("#bioSession").value = String(actId);
  fillSelect($("#bioClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#bioClass"), $("#bioSection"), "All sections", false);

  // Reports tab
  fillSelect($("#repSession"), refSessions);
  if (actId) $("#repSession").value = String(actId);
  fillSelect($("#repClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#repClass"), $("#repSection"), "All sections", false);

  // Examinations tab
  fillSelect($("#exSession"), refSessions);
  if (actId) $("#exSession").value = String(actId);
  fillSelect($("#emSession"), refSessions, { emptyLabel: "All sessions" });
  if (actId) $("#emSession").value = String(actId);
  fillSelect($("#emClass"), refClasses, { emptyLabel: "All classes" });
  bindClassSectionCascade($("#emClass"), $("#emSection"), "All sections", false);
  fillSelect($("#emSubject"), refSubjects, { emptyLabel: "All subjects" });
}

api("/me")
  .then((me) => {
    $("#who").textContent = me.username;
    return Promise.all([api("/exams"), loadRefs()]);
  })
  .then(([list]) => {
    exams = list;
    openTab(location.hash.slice(1));
  })
  .catch(() => location.replace("login.html?as=admin"));

$("#logout").addEventListener("click", async () => {
  await api("/logout", { method: "POST" }).catch(() => {});
  location.href = "login.html?as=admin";
});

$("#sideToggle").addEventListener("click", () => {
  $("#adminNav").classList.toggle("open");
});

// ----- tabs -----
const TABS = {
  summary: loadSummary,
  students: loadStudents,
  teachers: loadTeachersTab,
  classes: loadClassesTab,
  sections: loadSectionsTab,
  subjects: loadSubjectsTab,
  assignments: loadAssignmentsTab,
  attendance: loadAttendanceTab,
  biometrics: loadBiometricsTab,
  reports: loadReportsTab,
  examinations: loadExaminationsTab,
  sessions: loadSessionsTab,
  notices: loadNotices,
  messages: loadMessages,
};

function openTab(name) {
  if (!TABS[name]) name = "summary";
  $$(".tab").forEach((t) => (t.hidden = t.id !== "tab-" + name));
  $$("#adminNav a").forEach((a) => a.classList.toggle("on", a.dataset.tab === name));
  $("#adminNav").classList.remove("open");
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
  TABS[name]();
}
$$("#adminNav a").forEach((a) => a.addEventListener("click", (e) => {
  e.preventDefault();
  openTab(a.dataset.tab);
}));

// ----- summary -----
async function loadSummary() {
  let d;
  try { d = await api("/dashboard"); } catch (err) { return failed(err); }

  $("#summaryLine").innerHTML =
    `<b>${d.students}</b> students, <b>${d.teachers}</b> teachers (${d.active_teachers} active), ` +
    `<b>${d.class_count}</b> classes, <b>${d.section_count}</b> sections. ` +
    `Average GPA in the last exam was <b>${d.avg_gpa.toFixed(2)}</b> and <b>${d.pass_rate}%</b> passed.`;
  $("#examName").textContent = exams[0] ? `${exams[0].name}, ${exams[0].held}` : "";

  $("#classBars").innerHTML = d.classes.map((c) => `
    <tr data-class="${c.class}" class="click" title="Show class ${c.class} students">
      <th>${esc(c.name || "Class " + c.class)}</th>
      <td><div class="meter"><span style="width:${(c.avg_gpa / 5) * 100}%"></span></div></td>
      <td class="n">${c.avg_gpa.toFixed(2)}</td>
    </tr>`).join("");

  const most = Math.max(1, ...Object.values(d.grades));
  $("#gradeBars").innerHTML = ["A+", "A", "A-", "B", "C", "D", "F"].map((g) => {
    const n = d.grades[g] || 0;
    return `<tr><th>${gradeTag(g)}</th><td><div class="meter ${g === "F" ? "red" : ""}"><span style="width:${(n / most) * 100}%"></span></div></td><td class="n">${n}</td></tr>`;
  }).join("");

  $("#classTable").innerHTML = `<thead><tr><th>Class</th><th>Students</th><th>Sections</th><th>Avg. GPA</th><th></th></tr></thead><tbody>` +
    d.classes.map((c) => `<tr><td>${esc(c.name || "Class " + c.class)}</td><td>${c.students}</td><td>${c.sections}</td><td>${c.avg_gpa.toFixed(2)}</td><td><a href="#" data-class="${c.class}">View list</a></td></tr>`).join("") +
    `</tbody>`;

  $("#bloodTable").innerHTML = `<thead><tr><th>Group</th><th>Students</th><th>Group</th><th>Students</th></tr></thead><tbody>` +
    [0, 2, 4, 6].map((i) => `<tr>
      <td><b class="blood">${BLOOD[i]}</b></td><td>${d.blood_groups[BLOOD[i]] || 0}</td>
      <td><b class="blood">${BLOOD[i + 1]}</b></td><td>${d.blood_groups[BLOOD[i + 1]] || 0}</td></tr>`).join("") +
    `</tbody>`;

  $$("#tab-summary [data-class]").forEach((el) => el.addEventListener("click", (e) => {
    e.preventDefault();
    $("#fClass").value = el.dataset.class;
    $("#fClass").dispatchEvent(new Event("change"));
    openTab("students");
  }));

  const waiting = d.admissions + d.messages;
  $("#msgCount").hidden = !waiting;
  $("#msgCount").textContent = waiting;
}

// ----- students -----
async function loadStudents() {
  const q = new URLSearchParams();
  if ($("#fSession").value) q.set("session_id", $("#fSession").value);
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
      <td>${esc(s.class_name || ("Class " + s.class))} / ${esc(s.section_name || two(s.section))}</td>
      <td>${esc(s.session_name) || "-"}</td>
      <td>${esc(s.father_name)}</td>
      <td>${esc(s.mother_name)}</td>
      <td>${s.blood_group ? `<span class="blood">${esc(s.blood_group)}</span>` : "-"}</td>
      <td>${s.gpa.toFixed(2)} ${gradeTag(s.grade)}</td>
      <td class="acts">
        <a href="#" data-do="edit">Edit</a>
        <a href="#" data-do="del" class="del">Delete</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="9" class="muted">No student found.</td></tr>`;
}
$("#fSession").addEventListener("change", loadStudents);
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
  if (!confirm(`Delete ${name} (${roll})? Their marks and attendance will be deleted too.`)) return;
  try {
    await api("/students/" + roll, { method: "DELETE" });
    flash(name + " deleted");
    closeDlg($("#profileDlg"));
    await loadRefs();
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
          <p>Roll ${esc(s.roll)} &middot; ${esc(s.class_name || ("Class " + s.class))} &middot; ${esc(s.section_name || ("Section " + two(s.section)))} &middot; Roll in section ${two(s.class_roll)}</p>
        </div>
        <button class="x" type="button" data-close aria-label="Close">&times;</button>
      </div>
      <div class="dlg-body profile">
        <table class="facts">
          <tr><th>Session</th><td>${esc(s.session_name) || "-"}</td></tr>
          <tr><th>Admission Date</th><td>${esc(s.admission_date) || "-"}</td></tr>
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
        <button class="btn small outline" type="button" data-p="transfer">Transfer</button>
        <button class="btn small light" type="button" data-p="correct-roll">Correct Roll</button>
        <span style="flex:1"></span>
        <button class="btn small light" type="button" data-p="print">Print</button>
        <button class="btn small light" type="button" data-p="edit">Edit details</button>
        <button class="btn small" type="button" data-p="marks">Enter marks</button>
      </div>`;
    const box = $("#profileBox");
    wireExamLinks(box, draw);
    $('[data-p="del"]', box).onclick = () => removeStudent(s.roll, s.name);
    $('[data-p="transfer"]', box).onclick = () => transferStudentPrompt(s);
    $('[data-p="correct-roll"]', box).onclick = () => correctRollPrompt(s);
    $('[data-p="print"]', box).onclick = () => window.print();
    $('[data-p="edit"]', box).onclick = () => editStudent(s);
    $('[data-p="marks"]', box).onclick = () => enterMarks(s, d.results, d.subjects, d.results[i]?.exam_id);
  };
  draw(examIndex);
  openDlg($("#profileDlg"));
}

// ----- add / edit student -----
$("#addBtn").addEventListener("click", () => editStudent(null));

function options(list, current) {
  return list.map((v) => {
    const [val, text] = Array.isArray(v) ? v : [v, v];
    return `<option value="${esc(val)}"${String(val) === String(current) ? " selected" : ""}>${esc(text)}</option>`;
  }).join("");
}

function editStudent(s) {
  const isNew = !s;
  const defaultClass = refClasses.find((c) => String(c.code) === String($("#fClass").value)) || refClasses[0];
  s = s || {
    class_id: defaultClass ? defaultClass.id : "",
    class: defaultClass ? defaultClass.code : 3,
    section_id: defaultClass && defaultClass.sections[0] ? defaultClass.sections[0].id : "",
    section: 1,
    academic_session_id: activeSessionId(),
    class_roll: "",
    gender: "Male",
    religion: "Islam",
    blood_group: "",
  };
  const f = $("#editForm");
  f.innerHTML = `
    <div class="dlg-head">
      <div><h3>${isNew ? "New Student Admission" : "Edit Profile: " + esc(s.name)}</h3><p>Fields marked * are required</p></div>
      <button class="x" type="button" data-close aria-label="Close">&times;</button>
    </div>
    <div class="dlg-body">
      <label>Full name *<input name="name" value="${esc(s.name)}" required></label>
      ${isNew ? `
        <div class="row3">
          <label>Academic Session *<select name="academic_session_id" id="stuEditSession">${options(refSessions.map((x) => [x.id, x.name]), s.academic_session_id || activeSessionId())}</select></label>
          <label>Class *<select name="class_id" id="stuEditClass">${options(refClasses.map((c) => [c.id, c.name]), s.class_id)}</select></label>
          <label>Section *<select name="section_id" id="stuEditSection"></select></label>
        </div>
        <div class="roll-preview-box">
          <label style="margin:0;">Automatically Generated Roll Number (Read-Only)
            <input type="text" id="generatedRollInput" value="" placeholder="Generating..." readonly>
          </label>
          <small class="tiny" id="rollGenStatus">Calculating next available roll number...</small>
          <p class="msg bad" id="rollGenError" hidden></p>
        </div>
      ` : `
        <div class="roll-preview-box">
          <div class="row2">
            <label style="margin:0;">Roll Number (Immutable)
              <input type="text" value="${esc(s.roll)}" readonly>
            </label>
            <label style="margin:0;">Class / Section / Session
              <input type="text" value="${esc(s.class_name || ("Class " + s.class))} · ${esc(s.section_name || ("Section " + two(s.section)))} · ${esc(s.session_name)}" readonly>
            </label>
          </div>
          <small class="tiny">Editing a profile preserves the existing roll number. Use Transfer or Promote to change class/section.</small>
        </div>
      `}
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
      <button class="btn small" type="submit" id="stuSubmitBtn">${isNew ? "Admit Student" : "Save Profile"}</button>
    </div>`;

  let rollReady = !isNew;
  if (isNew) {
    const sesSel = $("#stuEditSession", f);
    const clsSel = $("#stuEditClass", f);
    const secSel = $("#stuEditSection", f);
    const rollInput = $("#generatedRollInput", f);
    const rollStatus = $("#rollGenStatus", f);
    const rollErr = $("#rollGenError", f);
    const submitBtn = $("#stuSubmitBtn", f);
    let rollReqToken = 0;

    const refreshSecs = () => {
      const secs = sectionsForClassId(clsSel.value);
      secSel.innerHTML = secs.map((sec) => `<option value="${sec.id}"${String(sec.id) === String(s.section_id) ? " selected" : ""}>${esc(sec.name)}</option>`).join("");
    };

    const fetchNextRoll = async () => {
      const token = ++rollReqToken;
      rollReady = false;
      submitBtn.disabled = true;
      rollErr.hidden = true;
      rollErr.textContent = "";
      rollInput.value = "";
      rollInput.placeholder = "Generating roll number...";
      rollStatus.textContent = "Checking existing students and calculating next roll...";

      const sesId = sesSel.value;
      const clsId = clsSel.value;
      const secId = secSel.value;
      if (!sesId || !clsId || !secId) {
        rollInput.placeholder = "Select session, class & section";
        rollStatus.textContent = "Please select Academic Session, Class, and Section.";
        return;
      }

      try {
        const res = await api(`/admin/students/next-roll?academic_session_id=${sesId}&class_id=${clsId}&section_id=${secId}`);
        if (token !== rollReqToken) return;
        rollInput.value = res.roll_number;
        rollStatus.textContent = `Format CCSSRR: Class ${two(res.class_code)} · Section ${two(res.section_code)} · Serial ${two(res.class_roll)} (verified on server on submit)`;
        rollReady = true;
        submitBtn.disabled = false;
      } catch (err) {
        if (token !== rollReqToken) return;
        rollInput.value = "";
        rollInput.placeholder = "Unavailable";
        rollStatus.textContent = "Roll generation failed.";
        rollErr.textContent = err.message;
        rollErr.hidden = false;
      }
    };

    sesSel.addEventListener("change", fetchNextRoll);
    clsSel.addEventListener("change", () => { refreshSecs(); fetchNextRoll(); });
    secSel.addEventListener("change", fetchNextRoll);
    refreshSecs();
    fetchNextRoll();
  }

  f.onsubmit = async (e) => {
    e.preventDefault();
    if (isNew && !rollReady) {
      return flash("Please wait for a valid roll number to be generated", false);
    }
    const d = Object.fromEntries(new FormData(f));
    const body = isNew ? {
      name: d.name,
      academic_session_id: +d.academic_session_id,
      class_id: +d.class_id,
      section_id: +d.section_id,
      father_name: d.father_name,
      mother_name: d.mother_name,
      date_of_birth: d.date_of_birth,
      blood_group: d.blood_group,
      religion: d.religion,
      gender: d.gender,
      phone: d.phone,
      address: d.address,
    } : {
      name: d.name,
      father_name: d.father_name,
      mother_name: d.mother_name,
      date_of_birth: d.date_of_birth,
      blood_group: d.blood_group,
      religion: d.religion,
      gender: d.gender,
      phone: d.phone,
      address: d.address,
    };
    try {
      const saved = await api(isNew ? "/students" : "/students/" + s.roll, { method: isNew ? "POST" : "PUT", body });
      closeDlg($("#editDlg"));
      flash(isNew ? `Admitted ${saved.name} with roll ${saved.roll}` : "Student profile saved");
      await loadRefs();
      loadStudents();
      if (!isNew && $("#profileDlg").classList.contains("show")) showProfile(saved.roll);
    } catch (err) { failed(err); }
  };
  openDlg($("#editDlg"));
}

async function transferStudentPrompt(s) {
  const clsStr = prompt(`Transfer ${s.name} (${s.roll})\nEnter target Class ID or Class Number (e.g. 6):`, String(s.class));
  if (clsStr === null) return;
  const targetCls = refClasses.find((c) => String(c.code) === clsStr.trim() || String(c.id) === clsStr.trim());
  if (!targetCls) return flash("Invalid target class", false);
  const secOptions = (targetCls.sections || []).map((x) => `${x.code}: ${x.name}`).join("\n");
  const secStr = prompt(`Target Class: ${targetCls.name}\nAvailable Sections:\n${secOptions}\n\nEnter target Section Code (e.g. 1 or 2):`, String(s.section));
  if (secStr === null) return;
  const targetSec = (targetCls.sections || []).find((x) => String(x.code) === secStr.trim() || String(x.id) === secStr.trim());
  if (!targetSec) return flash("Invalid target section", false);
  try {
    await api("/admin/student-assignments", {
      method: "POST",
      body: {
        student_id: s.id,
        class_id: targetCls.id,
        section_id: targetSec.id,
        academic_session_id: s.academic_session_id || activeSessionId(),
        class_roll: 0,
      },
    });
    flash(`${s.name} transferred to ${targetCls.name} - ${targetSec.name}`);
    closeDlg($("#profileDlg"));
    await loadRefs();
    loadStudents();
  } catch (err) { failed(err); }
}

async function correctRollPrompt(s) {
  const newRollStr = prompt(`Exceptional Roll Correction for ${s.name} (Current: ${s.roll})\nEnter new 2-digit serial roll in section (1-99):`, String(s.class_roll));
  if (newRollStr === null) return;
  const newCR = Number(newRollStr);
  if (!Number.isInteger(newCR) || newCR < 1 || newCR > 99) return flash("Serial roll must be between 1 and 99", false);
  const reason = prompt("Enter explicit reason for roll correction (min 5 chars, audited):");
  if (reason === null) return;
  const admin_password = prompt("Enter Admin password to authorize roll correction:");
  if (admin_password === null) return;
  try {
    const updated = await api(`/admin/students/${s.roll}/correct-roll`, {
      method: "POST",
      body: { new_class_roll: newCR, reason, admin_password },
    });
    flash(`Roll updated to ${updated.roll} (audited)`);
    closeDlg($("#profileDlg"));
    await loadRefs();
    loadStudents();
  } catch (err) { failed(err); }
}

// ----- promote students -----
$("#promoteBtn").addEventListener("click", openPromoteDialog);

function openPromoteDialog() {
  const f = $("#promoteForm");
  const actId = activeSessionId();
  f.innerHTML = `
    <div class="dlg-head">
      <div><h3>Promote Students to Next Class &amp; Section</h3><p>Move selected students from a source section into a target session, class and section</p></div>
      <button class="x" type="button" data-close aria-label="Close">&times;</button>
    </div>
    <div class="dlg-body">
      <div class="row3">
        <label>From Session<select id="pFromSes">${options(refSessions.map((x) => [x.id, x.name]), actId)}</select></label>
        <label>From Class<select id="pFromCls">${options(refClasses.map((x) => [x.id, x.name]), refClasses[0]?.id)}</select></label>
        <label>From Section<select id="pFromSec"></select></label>
      </div>
      <div class="row3">
        <label>To Session<select id="pToSes">${options(refSessions.map((x) => [x.id, x.name]), actId)}</select></label>
        <label>To Class<select id="pToCls">${options(refClasses.map((x) => [x.id, x.name]), refClasses[1]?.id || refClasses[0]?.id)}</select></label>
        <label>To Section<select id="pToSec"></select></label>
      </div>
      <div class="panel flush" style="margin-top:12px;">
        <div class="pad" style="padding-bottom:8px;display:flex;justify-content:space-between;align-items:center;">
          <b>Select Students to Promote</b>
          <label class="check" style="margin:0;"><input type="checkbox" id="pSelectAll" checked> Select All</label>
        </div>
        <div class="table-scroll" style="max-height:240px;overflow:auto;">
          <table class="list" id="pStuTable">
            <thead><tr><th></th><th>Roll</th><th>Name</th></tr></thead>
            <tbody></tbody>
          </table>
        </div>
      </div>
    </div>
    <div class="dlg-foot">
      <button class="btn small light" type="button" data-close>Cancel</button>
      <button class="btn small" type="submit">Promote Selected Students</button>
    </div>`;

  bindClassSectionCascade($("#pFromCls", f), $("#pFromSec", f), null, false);
  bindClassSectionCascade($("#pToCls", f), $("#pToSec", f), null, false);

  const loadSourceStudents = async () => {
    const q = new URLSearchParams({
      session_id: $("#pFromSes", f).value,
      class_id: $("#pFromCls", f).value,
      section_id: $("#pFromSec", f).value,
    });
    const list = await api("/students?" + q).catch(() => []);
    $("#pStuTable tbody", f).innerHTML = list.length ? list.map((st) => `
      <tr>
        <td><input type="checkbox" class="pStuChk" value="${st.id}" checked style="width:auto;margin:0;"></td>
        <td class="mono">${esc(st.roll)}</td>
        <td>${esc(st.name)}</td>
      </tr>`).join("") : `<tr><td colspan="3" class="muted">No students in this section.</td></tr>`;
  };
  $("#pFromSes", f).onchange = loadSourceStudents;
  $("#pFromCls", f).onchange = loadSourceStudents;
  $("#pFromSec", f).onchange = loadSourceStudents;
  $("#pSelectAll", f).onchange = (e) => $$(".pStuChk", f).forEach((c) => { c.checked = e.target.checked; });
  loadSourceStudents();

  f.onsubmit = async (e) => {
    e.preventDefault();
    const student_ids = $$(".pStuChk:checked", f).map((c) => +c.value);
    if (!student_ids.length) return flash("Please select at least one student", false);
    try {
      const res = await api("/admin/students/promote", {
        method: "POST",
        body: {
          from_session_id: +$("#pFromSes", f).value,
          from_class_id: +$("#pFromCls", f).value,
          from_section_id: +$("#pFromSec", f).value,
          to_session_id: +$("#pToSes", f).value,
          to_class_id: +$("#pToCls", f).value,
          to_section_id: +$("#pToSec", f).value,
          student_ids,
        },
      });
      closeDlg($("#promoteDlg"));
      flash(`Promoted ${res.promoted} student(s)`);
      await loadRefs();
      loadStudents();
    } catch (err) { failed(err); }
  };
  openDlg($("#promoteDlg"));
}

// ----- marks (legacy profile marksheet entry) -----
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

// ----- Teacher Management -----
async function loadTeachersTab() {
  let list;
  try { list = await api("/admin/teachers"); } catch (err) { return failed(err); }
  refTeachers = list;
  $("#teacherTable tbody").innerHTML = list.length ? list.map((t) => `
    <tr data-id="${t.id}">
      <td class="mono"><b>${esc(t.teacher_code)}</b></td>
      <td><b>${esc(t.name)}</b></td>
      <td>${esc(t.designation)}</td>
      <td>${esc(t.subject)}</td>
      <td>${esc(t.email || "-")}${t.phone ? `<br><small class="muted">${esc(t.phone)}</small>` : ""}</td>
      <td>${t.assignment_count}</td>
      <td><span class="pill ${t.is_active ? "active" : "inactive"}">${t.is_active ? "Active" : "Inactive"}</span></td>
      <td class="acts">
        <a href="#" data-tact="edit">Edit</a>
        <a href="#" data-tact="toggle">${t.is_active ? "Deactivate" : "Activate"}</a>
        <a href="#" data-tact="pw">Reset Password</a>
        <a href="#" data-tact="del" class="del">Delete</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="8" class="muted">No teachers registered yet.</td></tr>`;
}

$("#addTeacherBtn").addEventListener("click", () => openTeacherModal(null));

$("#teacherTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-tact]");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.id;
  const t = refTeachers.find((x) => x.id === id);
  if (!t) return;
  const act = a.dataset.tact;
  if (act === "edit") return openTeacherModal(t);
  if (act === "toggle") {
    try {
      await api(`/admin/teachers/${id}/status`, { method: "PUT", body: { is_active: !t.is_active } });
      flash(`${t.name} ${t.is_active ? "deactivated" : "activated"}`);
      await loadRefs();
      loadTeachersTab();
    } catch (err) { failed(err); }
  }
  if (act === "pw") {
    const pw = prompt(`Enter a new password (min 6 characters) for ${t.name} (${t.teacher_code}):`);
    if (pw === null) return;
    if (pw.length < 6) return flash("Password must be at least 6 characters", false);
    try {
      await api(`/admin/teachers/${id}/reset-password`, { method: "POST", body: { password: pw } });
      flash(`Password reset for ${t.teacher_code}`);
    } catch (err) { failed(err); }
  }
  if (act === "del") {
    if (!confirm(`Delete teacher ${t.name} (${t.teacher_code})? Their assignments will be removed while historical attendance/marks are preserved.`)) return;
    try {
      await api(`/admin/teachers/${id}`, { method: "DELETE" });
      flash(`Deleted ${t.name}`);
      await loadRefs();
      loadTeachersTab();
    } catch (err) { failed(err); }
  }
});

function openTeacherModal(t) {
  const isNew = !t;
  t = t || { name: "", designation: "Assistant Teacher", subject: "Mathematics", qualification: "", email: "", phone: "", is_active: true };
  const f = $("#teacherForm");
  f.innerHTML = `
    <div class="dlg-head">
      <div><h3>${isNew ? "Create Teacher Account" : "Edit Teacher: " + esc(t.teacher_code)}</h3><p>${isNew ? "A unique Teacher ID will be generated automatically" : "Update teacher profile details"}</p></div>
      <button class="x" type="button" data-close aria-label="Close">&times;</button>
    </div>
    <div class="dlg-body">
      <div class="row2">
        <label>Full Name *<input name="name" value="${esc(t.name)}" required></label>
        <label>Designation *<input name="designation" value="${esc(t.designation)}" required></label>
        <label>Primary Subject *<input name="subject" value="${esc(t.subject)}" required></label>
        <label>Qualification<input name="qualification" value="${esc(t.qualification)}"></label>
        <label>Email<input name="email" type="email" value="${esc(t.email)}"></label>
        <label>Phone<input name="phone" value="${esc(t.phone)}"></label>
      </div>
      ${isNew ? `<label>Initial Password (min 6 chars) *<input name="password" type="password" minlength="6" required></label>` : ""}
      <label class="check"><input type="checkbox" name="is_active" ${t.is_active ? "checked" : ""}> Account is Active</label>
    </div>
    <div class="dlg-foot">
      <button class="btn small light" type="button" data-close>Cancel</button>
      <button class="btn small" type="submit">${isNew ? "Create Account" : "Save Changes"}</button>
    </div>`;

  f.onsubmit = async (e) => {
    e.preventDefault();
    const d = Object.fromEntries(new FormData(f));
    const body = {
      name: d.name,
      designation: d.designation,
      subject: d.subject,
      qualification: d.qualification,
      email: d.email,
      phone: d.phone,
      is_active: d.is_active === "on",
    };
    if (isNew) body.password = d.password;
    try {
      const saved = await api(isNew ? "/admin/teachers" : `/admin/teachers/${t.id}`, { method: isNew ? "POST" : "PUT", body });
      closeDlg($("#teacherDlg"));
      flash(isNew ? `Teacher created! ID: ${saved.teacher_code}` : "Teacher updated");
      await loadRefs();
      loadTeachersTab();
    } catch (err) { failed(err); }
  };
  openDlg($("#teacherDlg"));
}

// ----- Class Management -----
async function loadClassesTab() {
  let list;
  try { list = await api("/admin/classes"); } catch (err) { return failed(err); }
  refClasses = list;
  $("#classesManageTable tbody").innerHTML = list.map((c) => `
    <tr data-id="${c.id}">
      <td class="mono">${c.code}</td>
      <td><b>${esc(c.name)}</b></td>
      <td class="wrap-text">${(c.sections || []).map((s) => esc(s.name)).join(", ") || "-"}</td>
      <td>${c.student_count}</td>
      <td class="acts">
        <a href="#" data-cact="edit">Edit</a>
        <a href="#" data-cact="del" class="del">Delete</a>
      </td>
    </tr>`).join("");
}

$("#classForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  const sections = String(d.get("sections") || "").split(",").map((x) => x.trim()).filter(Boolean);
  try {
    await api("/admin/classes", { method: "POST", body: { code: +d.get("code"), name: d.get("name"), sections } });
    e.target.reset();
    e.target.sections.value = "Section A, Section B";
    flash("Class created");
    await loadRefs();
    loadClassesTab();
  } catch (err) { failed(err); }
});

$("#classesManageTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-cact]");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.id;
  const c = refClasses.find((x) => x.id === id);
  if (!c) return;
  if (a.dataset.cact === "edit") {
    const name = prompt("Class name:", c.name);
    if (!name || !name.trim()) return;
    try {
      await api(`/admin/classes/${id}`, { method: "PUT", body: { name: name.trim() } });
      flash("Class updated");
      await loadRefs();
      loadClassesTab();
    } catch (err) { failed(err); }
  }
  if (a.dataset.cact === "del") {
    if (!confirm(`Delete ${c.name}?`)) return;
    try {
      await api(`/admin/classes/${id}`, { method: "DELETE" });
      flash("Class deleted");
      await loadRefs();
      loadClassesTab();
    } catch (err) { failed(err); }
  }
});

// ----- Section Management -----
async function loadSectionsTab() {
  const q = $("#secFilterClass").value ? `?class_id=${$("#secFilterClass").value}` : "";
  let list;
  try { list = await api("/admin/sections" + q); } catch (err) { return failed(err); }
  $("#sectionsManageTable tbody").innerHTML = list.length ? list.map((s) => `
    <tr data-id="${s.id}" data-name="${esc(s.name)}">
      <td><b>${esc(s.class_name)}</b></td>
      <td class="mono">${two(s.code)}</td>
      <td>${esc(s.name)}</td>
      <td>${s.student_count}</td>
      <td class="acts">
        <a href="#" data-sact="edit">Rename</a>
        <a href="#" data-sact="del" class="del">Delete</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="5" class="muted">No sections found.</td></tr>`;
}
$("#secFilterClass").addEventListener("change", loadSectionsTab);

$("#sectionForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/admin/sections", {
      method: "POST",
      body: { class_id: +d.get("class_id"), name: d.get("name"), code: Number(d.get("code") || 0) },
    });
    e.target.name.value = "";
    e.target.code.value = "";
    flash("Section added");
    await loadRefs();
    loadSectionsTab();
  } catch (err) { failed(err); }
});

$("#sectionsManageTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-sact]");
  if (!a) return;
  e.preventDefault();
  const tr = a.closest("tr");
  const id = +tr.dataset.id;
  if (a.dataset.sact === "edit") {
    const name = prompt("Section name:", tr.dataset.name);
    if (!name || !name.trim()) return;
    try {
      await api(`/admin/sections/${id}`, { method: "PUT", body: { name: name.trim() } });
      flash("Section renamed");
      await loadRefs();
      loadSectionsTab();
    } catch (err) { failed(err); }
  }
  if (a.dataset.sact === "del") {
    if (!confirm(`Delete ${tr.dataset.name}?`)) return;
    try {
      await api(`/admin/sections/${id}`, { method: "DELETE" });
      flash("Section deleted");
      await loadRefs();
      loadSectionsTab();
    } catch (err) { failed(err); }
  }
});

// ----- Subject Management -----
async function loadSubjectsTab() {
  let list;
  try { list = await api("/admin/subjects"); } catch (err) { return failed(err); }
  refSubjects = list;
  renderSubjectClassChecks([]);
  const classById = Object.fromEntries(refClasses.map((c) => [c.id, c.name]));
  $("#subjectsTable tbody").innerHTML = list.map((s) => `
    <tr data-id="${s.id}">
      <td class="mono">${esc(s.code || "-")}</td>
      <td><b>${esc(s.name)}</b></td>
      <td class="wrap-text">${(s.class_ids || []).map((cid) => esc(classById[cid] || cid)).join(", ") || "-"}</td>
      <td class="acts">
        <a href="#" data-subact="edit">Edit</a>
        <a href="#" data-subact="del" class="del">Delete</a>
      </td>
    </tr>`).join("");
}

function renderSubjectClassChecks(selected) {
  const set = new Set(selected.map(Number));
  $("#subjectClassChecks").innerHTML = refClasses.map((c) => `
    <label class="check" style="margin:0;font-weight:400;">
      <input type="checkbox" name="class_ids" value="${c.id}" ${set.has(c.id) ? "checked" : ""}> ${esc(c.name)}
    </label>`).join("");
}

$("#subjectCancelBtn").addEventListener("click", () => {
  const f = $("#subjectForm");
  f.reset();
  f.id.value = "";
  $("#subjectCancelBtn").hidden = true;
  renderSubjectClassChecks([]);
});

$("#subjectForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = e.target;
  const id = f.id.value;
  const class_ids = $$('input[name="class_ids"]:checked', f).map((c) => +c.value);
  try {
    await api(id ? `/admin/subjects/${id}` : "/admin/subjects", {
      method: id ? "PUT" : "POST",
      body: { name: f.name.value, code: f.code.value, class_ids },
    });
    f.reset();
    f.id.value = "";
    $("#subjectCancelBtn").hidden = true;
    flash(id ? "Subject updated" : "Subject created");
    await loadRefs();
    loadSubjectsTab();
  } catch (err) { failed(err); }
});

$("#subjectsTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-subact]");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.id;
  const s = refSubjects.find((x) => x.id === id);
  if (!s) return;
  if (a.dataset.subact === "edit") {
    const f = $("#subjectForm");
    f.id.value = s.id;
    f.name.value = s.name;
    f.code.value = s.code;
    renderSubjectClassChecks(s.class_ids || []);
    $("#subjectCancelBtn").hidden = false;
  }
  if (a.dataset.subact === "del") {
    if (!confirm(`Delete subject ${s.name}?`)) return;
    try {
      await api(`/admin/subjects/${id}`, { method: "DELETE" });
      flash("Subject deleted");
      await loadRefs();
      loadSubjectsTab();
    } catch (err) { failed(err); }
  }
});

// ----- Teacher Assignments -----
async function loadAssignmentsTab() {
  const q = new URLSearchParams();
  if ($("#afTeacher").value) q.set("teacher_id", $("#afTeacher").value);
  if ($("#afSession").value) q.set("session_id", $("#afSession").value);
  if ($("#afClass").value) q.set("class_id", $("#afClass").value);
  if ($("#afSection").value) q.set("section_id", $("#afSection").value);
  let list;
  try { list = await api("/admin/assignments?" + q); } catch (err) { return failed(err); }
  $("#assignmentsTable tbody").innerHTML = list.length ? list.map((a) => `
    <tr data-id="${a.id}">
      <td>${esc(a.session_name)}</td>
      <td><b>${esc(a.teacher_name)}</b> <small class="mono muted">${esc(a.teacher_code)}</small></td>
      <td>${esc(a.class_name)}</td>
      <td>${esc(a.section_name)}</td>
      <td>${esc(a.subject_name)}</td>
      <td>${a.is_class_teacher ? `<span class="pill active">Class Teacher</span>` : "Subject Teacher"}</td>
      <td class="acts"><a href="#" data-aact="del" class="del">Remove</a></td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No assignments found.</td></tr>`;

  await loadStudentCourseFormOptions();
  await loadStudentCoursesTable();
}

async function loadStudentCourseFormOptions() {
  const sesId = $("#scSession").value;
  const q = sesId ? `?session_id=${sesId}` : "";
  try {
    const stus = await api("/students" + q);
    fillSelect($("#scStudent"), stus, { labelFn: (s) => `${s.roll} - ${s.name} (${s.class_name || ("Class " + s.class)} ${s.section_name || ""})` });
  } catch (_) {}
}

async function loadStudentCoursesTable() {
  const q = new URLSearchParams();
  if ($("#scfSession").value) q.set("session_id", $("#scfSession").value);
  if ($("#scfClass").value) q.set("class_id", $("#scfClass").value);
  if ($("#scfSection").value) q.set("section_id", $("#scfSection").value);
  if ($("#scfSubject").value) q.set("subject_id", $("#scfSubject").value);
  let list;
  try { list = await api("/admin/student-courses?" + q); } catch (err) { return failed(err); }
  $("#stuCoursesTable tbody").innerHTML = list.length ? list.map((e) => `
    <tr data-scid="${e.id}">
      <td>${esc(e.session_name)}</td>
      <td class="mono">${esc(e.student_roll)}</td>
      <td><b>${esc(e.student_name)}</b></td>
      <td>${esc(e.class_name)} &middot; ${esc(e.section_name)}</td>
      <td><b>${esc(e.subject_name)}</b></td>
      <td>${esc(e.teacher_name) || '<span class="muted">Not assigned</span>'}</td>
      <td class="acts"><a href="#" data-scact="del" class="del">Unenroll</a></td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No student course enrollments found.</td></tr>`;
}

$("#scSession").addEventListener("change", loadStudentCourseFormOptions);
["#scfSession", "#scfClass", "#scfSection", "#scfSubject"].forEach((s) => $(s).addEventListener("change", loadStudentCoursesTable));

$("#stuCourseForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/admin/student-courses", {
      method: "POST",
      body: {
        academic_session_id: +d.get("academic_session_id"),
        student_id: +d.get("student_id"),
        subject_id: +d.get("subject_id"),
      },
    });
    flash("Student enrolled in course");
    loadStudentCoursesTable();
  } catch (err) { failed(err); }
});

$("#stuCoursesTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-scact='del']");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.scid;
  if (!confirm("Remove student from this course?")) return;
  try {
    await api(`/admin/student-courses/${id}`, { method: "DELETE" });
    flash("Student unenrolled from course");
    loadStudentCoursesTable();
  } catch (err) { failed(err); }
});

["#afTeacher", "#afSession", "#afClass", "#afSection"].forEach((s) => $(s).addEventListener("change", loadAssignmentsTab));

$("#assignForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/admin/assignments", {
      method: "POST",
      body: {
        academic_session_id: +d.get("academic_session_id"),
        teacher_id: +d.get("teacher_id"),
        class_id: +d.get("class_id"),
        section_id: +d.get("section_id"),
        subject_id: +d.get("subject_id"),
        is_class_teacher: d.get("is_class_teacher") === "on",
      },
    });
    flash("Teacher assigned successfully");
    loadAssignmentsTab();
  } catch (err) { failed(err); }
});

$("#assignmentsTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-aact='del']");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.id;
  if (!confirm("Remove this teacher assignment?")) return;
  try {
    await api(`/admin/assignments/${id}`, { method: "DELETE" });
    flash("Assignment removed");
    loadAssignmentsTab();
  } catch (err) { failed(err); }
});

// ----- Attendance Management -----
function statusPill(st) {
  return `<span class="pill ${esc(String(st).toLowerCase())}">${esc(st)}</span>`;
}

async function loadAttendanceTab() {
  if (!$("#attDate").value) $("#attDate").value = new Date().toISOString().slice(0, 10);
  try {
    const perms = await api("/admin/settings/attendance");
    $("#permEditAtt").checked = perms.teacher_can_edit_attendance;
    $("#permEditMarks").checked = perms.teacher_can_edit_marks;
  } catch (err) { /* ignore */ }
  loadAdminAttendanceList();
}

async function loadAdminAttendanceList() {
  const q = new URLSearchParams();
  if ($("#attSession").value) q.set("session_id", $("#attSession").value);
  if ($("#attClass").value) q.set("class_id", $("#attClass").value);
  if ($("#attSection").value) q.set("section_id", $("#attSection").value);
  if ($("#attDate").value) q.set("date", $("#attDate").value);
  let list;
  try { list = await api("/admin/attendance?" + q); } catch (err) { return failed(err); }
  $("#adminAttTable tbody").innerHTML = list.length ? list.map((r) => `
    <tr>
      <td>${niceDate(r.attendance_date)}</td>
      <td>${esc(r.session_name)}</td>
      <td>${esc(r.class_name)}</td>
      <td>${esc(r.section_name)}</td>
      <td class="mono">${esc(r.student_roll)}</td>
      <td><b>${esc(r.student_name)}</b></td>
      <td>${esc(r.subject_name)}</td>
      <td>${statusPill(r.status)}</td>
      <td>${(r.verification_method === "FACE" || r.verification_method === "FACE_RECOGNITION") ? `<span class="pill active">FACE</span>` : `<span class="pill stopped">${esc(r.verification_method || "MANUAL")}</span>`}</td>
      <td>${esc(r.teacher_name)}</td>
    </tr>`).join("") : `<tr><td colspan="10" class="muted">No attendance records match this filter.</td></tr>`;
}

$("#attLoadBtn").addEventListener("click", loadAdminAttendanceList);

$("#savePermsBtn").addEventListener("click", async () => {
  try {
    await api("/admin/settings/attendance", {
      method: "PUT",
      body: {
        teacher_can_edit_attendance: $("#permEditAtt").checked,
        teacher_can_edit_marks: $("#permEditMarks").checked,
      },
    });
    flash("Teacher permissions updated");
  } catch (err) { failed(err); }
});

$("#attTakeBtn").addEventListener("click", async () => {
  const ses = $("#attSession").value;
  const cls = $("#attClass").value;
  const sec = $("#attSection").value;
  const dt = $("#attDate").value;
  if (!ses || !cls || !sec || !dt) {
    return flash("Select a specific Session, Class, Section and Date first", false);
  }
  const [students, existing] = await Promise.all([
    api(`/students?session_id=${ses}&class_id=${cls}&section_id=${sec}`),
    api(`/admin/attendance?session_id=${ses}&class_id=${cls}&section_id=${sec}&date=${dt}`),
  ]);
  const byStudent = Object.fromEntries(existing.map((x) => [x.student_id, x]));
  const cObj = refClasses.find((c) => String(c.id) === String(cls));
  const sObj = cObj ? (cObj.sections || []).find((s) => String(s.id) === String(sec)) : null;
  $("#adminTakeAttTitle").textContent = `${cObj ? cObj.name : ""} - ${sObj ? sObj.name : ""} (${niceDate(dt)})`;
  $("#adminTakeAttTable tbody").innerHTML = students.length ? students.map((st) => {
    const cur = byStudent[st.id] ? byStudent[st.id].status : "Present";
    const rem = byStudent[st.id] ? byStudent[st.id].remarks : "";
    return `<tr data-sid="${st.id}">
      <td class="mono">${esc(st.roll)}</td>
      <td><b>${esc(st.name)}</b></td>
      <td>
        <div class="att-radios">
          ${["Present", "Absent", "Late", "Leave"].map((opt) => `
            <label class="att-opt ${cur === opt ? "on-" + opt : ""}">
              <input type="radio" name="st-${st.id}" value="${opt}" ${cur === opt ? "checked" : ""}> ${opt}
            </label>`).join("")}
        </div>
      </td>
      <td><input type="text" class="att-rem" value="${esc(rem)}" placeholder="Optional note" style="margin:0;"></td>
    </tr>`;
  }).join("") : `<tr><td colspan="4" class="muted">No students enrolled in this section.</td></tr>`;
  $("#adminTakeAttBox").hidden = false;
});

$("#adminTakeAttTable").addEventListener("change", (e) => {
  if (e.target.type === "radio") {
    const row = e.target.closest("tr");
    $$(".att-opt", row).forEach((lbl) => { lbl.className = "att-opt"; });
    e.target.closest(".att-opt").classList.add("on-" + e.target.value);
  }
});

$("#adminTakeAttClose").addEventListener("click", () => { $("#adminTakeAttBox").hidden = true; });

$("#adminTakeAttForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const records = $$("#adminTakeAttTable tbody tr[data-sid]").map((tr) => ({
    student_id: +tr.dataset.sid,
    status: $('input[type="radio"]:checked', tr).value,
    remarks: $(".att-rem", tr).value,
  }));
  if (!records.length) return;
  try {
    await api("/admin/attendance", {
      method: "PUT",
      body: {
        academic_session_id: +$("#attSession").value,
        class_id: +$("#attClass").value,
        section_id: +$("#attSection").value,
        attendance_date: $("#attDate").value,
        records,
      },
    });
    flash("Section attendance saved");
    $("#adminTakeAttBox").hidden = true;
    loadAdminAttendanceList();
  } catch (err) { failed(err); }
});

// ----- Attendance Reports -----
async function loadReportsTab() {
  const q = new URLSearchParams();
  if ($("#repSession").value) q.set("session_id", $("#repSession").value);
  if ($("#repClass").value) q.set("class_id", $("#repClass").value);
  if ($("#repSection").value) q.set("section_id", $("#repSection").value);
  if ($("#repFrom").value) q.set("from", $("#repFrom").value);
  if ($("#repTo").value) q.set("to", $("#repTo").value);
  let d;
  try { d = await api("/admin/attendance/reports?" + q); } catch (err) { return failed(err); }

  $("#repClassTable tbody").innerHTML = (d.classes || []).length ? d.classes.map((c) => `
    <tr>
      <td><b>${esc(c.class_name)}</b></td>
      <td>${c.total_records}</td>
      <td>${c.present}</td>
      <td>${c.absent}</td>
      <td>${c.late}</td>
      <td>${c.leave}</td>
      <td><b>${c.percentage}%</b></td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No class data for this selection.</td></tr>`;

  $("#repSectionTable tbody").innerHTML = d.sections.length ? d.sections.map((s) => `
    <tr>
      <td><b>${esc(s.class_name)}</b></td>
      <td>${esc(s.section_name)}</td>
      <td>${s.total_records}</td>
      <td>${s.present}</td>
      <td>${s.absent}</td>
      <td>${s.late}</td>
      <td>${s.leave}</td>
      <td><b>${s.percentage}%</b></td>
    </tr>`).join("") : `<tr><td colspan="8" class="muted">No data for this selection.</td></tr>`;

  $("#repStudentTable tbody").innerHTML = d.students.length ? d.students.map((s) => `
    <tr>
      <td class="mono">${esc(s.roll)}</td>
      <td><b>${esc(s.name)}</b></td>
      <td>${esc(s.class_name)}</td>
      <td>${esc(s.section_name)}</td>
      <td>${s.total_classes}</td>
      <td>${s.total_present}</td>
      <td>${s.total_absent}</td>
      <td>${s.total_late}</td>
      <td>${s.total_leave}</td>
      <td><b>${s.attendance_percentage}%</b></td>
    </tr>`).join("") : `<tr><td colspan="10" class="muted">No students found.</td></tr>`;
  lastAdminReport = d;
}
let lastAdminReport = null;
$("#repLoadBtn").addEventListener("click", loadReportsTab);
$("#repExportBtn").addEventListener("click", () => {
  if (!lastAdminReport || !lastAdminReport.students || !lastAdminReport.students.length) {
    return flash("Generate a report with student rows first", false);
  }
  const header = ["Roll", "Student Name", "Class", "Section", "Total", "Present", "Absent", "Late", "Leave", "Attendance %"];
  const lines = [header.join(",")].concat(lastAdminReport.students.map((s) => [
    s.roll, `"${String(s.name || "").replace(/"/g, '""')}"`, `"${s.class_name}"`, `"${s.section_name}"`,
    s.total_classes, s.total_present, s.total_absent, s.total_late, s.total_leave, s.attendance_percentage,
  ].join(",")));
  const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "admin-attendance-report.csv";
  a.click();
  URL.revokeObjectURL(url);
});

// ----- Examination Marks -----
async function loadExaminationsTab() {
  await Promise.all([loadConfiguredExaminations(), loadAllExaminationMarks()]);
}

async function loadConfiguredExaminations() {
  let list;
  try { list = await api("/admin/examinations"); } catch (err) { return failed(err); }
  $("#examsManageTable tbody").innerHTML = list.length ? list.map((ex) => `
    <tr data-id="${ex.id}">
      <td>${esc(ex.session_name)}</td>
      <td><b>${esc(ex.name)}</b></td>
      <td>${esc(ex.exam_type)}</td>
      <td>${ex.max_marks}</td>
      <td>${esc(ex.held) || "-"}</td>
      <td class="acts"><a href="#" data-exact="del" class="del">Delete</a></td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No examinations configured.</td></tr>`;
}

$("#examCreateForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/admin/examinations", {
      method: "POST",
      body: {
        academic_session_id: +d.get("academic_session_id"),
        exam_type: d.get("exam_type"),
        name: d.get("name"),
        held: d.get("held"),
        max_marks: +d.get("max_marks"),
      },
    });
    e.target.name.value = "";
    e.target.held.value = "";
    flash("Examination created");
    loadConfiguredExaminations();
  } catch (err) { failed(err); }
});

$("#examsManageTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-exact='del']");
  if (!a) return;
  e.preventDefault();
  if (!confirm("Delete this examination and its marks?")) return;
  const id = +a.closest("tr").dataset.id;
  try {
    await api(`/admin/examinations/${id}`, { method: "DELETE" });
    flash("Examination deleted");
    loadExaminationsTab();
  } catch (err) { failed(err); }
});

async function loadAllExaminationMarks() {
  const q = new URLSearchParams();
  if ($("#emSession").value) q.set("session_id", $("#emSession").value);
  if ($("#emClass").value) q.set("class_id", $("#emClass").value);
  if ($("#emSection").value) q.set("section_id", $("#emSection").value);
  if ($("#emType").value) q.set("exam_type", $("#emType").value);
  if ($("#emSubject").value) q.set("subject_id", $("#emSubject").value);
  let list;
  try { list = await api("/admin/examination-marks?" + q); } catch (err) { return failed(err); }
  $("#emMarksTable tbody").innerHTML = list.length ? list.map((m) => `
    <tr>
      <td><b>${esc(m.examination_name)}</b></td>
      <td>${esc(m.exam_type)}</td>
      <td>${esc(m.class_name)}</td>
      <td>${esc(m.section_name)}</td>
      <td class="mono">${esc(m.student_roll)}</td>
      <td>${esc(m.student_name)}</td>
      <td>${esc(m.subject_name)}</td>
      <td><b>${m.obtained_marks}</b> / ${m.max_marks}</td>
      <td>${m.percentage}%</td>
      <td>${gradeTag(m.grade)}</td>
      <td>${esc(m.teacher_name)}</td>
    </tr>`).join("") : `<tr><td colspan="11" class="muted">No examination marks entered yet.</td></tr>`;
}
$("#emLoadBtn").addEventListener("click", loadAllExaminationMarks);

// ----- Academic Sessions -----
async function loadSessionsTab() {
  let list;
  try { list = await api("/admin/sessions"); } catch (err) { return failed(err); }
  refSessions = list;
  $("#sessionsTable tbody").innerHTML = list.map((s) => `
    <tr data-id="${s.id}">
      <td><b>${esc(s.name)}</b></td>
      <td>${esc(s.start_date) || "-"}</td>
      <td>${esc(s.end_date) || "-"}</td>
      <td><span class="pill ${s.is_active ? "active" : "leave"}">${s.is_active ? "Active" : "Inactive"}</span></td>
      <td class="acts">
        ${s.is_active ? "" : `<a href="#" data-sesact="activate">Set Active</a>`}
        ${s.is_active ? "" : `<a href="#" data-sesact="del" class="del">Delete</a>`}
      </td>
    </tr>`).join("");
}

$("#sessionForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const d = new FormData(e.target);
  try {
    await api("/admin/sessions", {
      method: "POST",
      body: {
        name: d.get("name"),
        start_date: d.get("start_date"),
        end_date: d.get("end_date"),
        is_active: d.get("is_active") === "on",
      },
    });
    e.target.reset();
    flash("Academic session created");
    await loadRefs();
    loadSessionsTab();
  } catch (err) { failed(err); }
});

$("#sessionsTable tbody").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-sesact]");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.id;
  const s = refSessions.find((x) => x.id === id);
  if (!s) return;
  if (a.dataset.sesact === "activate") {
    try {
      await api(`/admin/sessions/${id}`, { method: "PUT", body: { name: s.name, start_date: s.start_date, end_date: s.end_date, is_active: true } });
      flash(`${s.name} is now active`);
      await loadRefs();
      loadSessionsTab();
    } catch (err) { failed(err); }
  }
  if (a.dataset.sesact === "del") {
    if (!confirm(`Delete session ${s.name}?`)) return;
    try {
      await api(`/admin/sessions/${id}`, { method: "DELETE" });
      flash("Session deleted");
      await loadRefs();
      loadSessionsTab();
    } catch (err) { failed(err); }
  }
});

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

// ----- Face Recognition & Biometric Management -----
async function loadBiometricsTab() {
  const q = new URLSearchParams();
  if ($("#bioSession").value) q.set("session_id", $("#bioSession").value);
  if ($("#bioClass").value) q.set("class_id", $("#bioClass").value);
  if ($("#bioSection").value) q.set("section_id", $("#bioSection").value);
  let d;
  try { d = await api("/admin/face-attendance/overview?" + q); } catch (err) { return failed(err); }

  const st = d.settings || {};
  $("#bioEnabledChk").checked = !!st.biometric_attendance_enabled;
  $("#bioRetentionDays").value = st.biometric_retention_days || 365;
  $("#bioThreshold").value = st.biometric_match_threshold || 0.55;

  $("#bioSessionsTable tbody").innerHTML = (d.sessions || []).length ? d.sessions.map((s) => `
    <tr>
      <td class="mono">${esc(s.session_code)}</td>
      <td>${niceDate(s.attendance_date)}</td>
      <td>${esc(s.teacher_name)}</td>
      <td>${esc(s.class_name)}</td>
      <td>${esc(s.section_name)}</td>
      <td>${esc(s.subject_name)}</td>
      <td><span class="pill ${esc(s.status.toLowerCase())}">${esc(s.status)}</span></td>
      <td><b>${s.present_count}</b> / ${s.total_students}</td>
      <td class="acts"><a href="#" data-bio-open="${s.id}">Inspect / Verify</a></td>
    </tr>`).join("") : `<tr><td colspan="9" class="muted">No attendance sessions recorded yet.</td></tr>`;

  $("#bioProfilesTable tbody").innerHTML = (d.profiles || []).length ? d.profiles.map((p) => `
    <tr>
      <td class="mono">${esc(p.roll)}</td>
      <td><b>${esc(p.name)}</b></td>
      <td>${esc(p.class_name)} / ${esc(p.section_name)}</td>
      <td>${p.registered ? `<span class="pill active">Registered</span>` : `<span class="pill stopped">Not Registered</span>`}</td>
      <td><span class="pill ${esc(p.consent_status.toLowerCase())}">${esc(p.consent_status)}</span></td>
      <td>${esc(p.registration_date) || "-"}</td>
      <td>${esc(p.retention_expires_at) || "-"}</td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No students found.</td></tr>`;

  $("#bioDeletionTable tbody").innerHTML = (d.deletion_requests || []).length ? d.deletion_requests.map((dr) => `
    <tr data-drid="${dr.id}">
      <td>${esc(dr.requested_at)}</td>
      <td class="mono">${esc(dr.roll)}</td>
      <td><b>${esc(dr.student_name)}</b></td>
      <td class="wrap-text">${esc(dr.reason) || "-"}</td>
      <td><span class="pill ${esc(dr.status.toLowerCase())}">${esc(dr.status)}</span></td>
      <td class="acts">
        ${dr.status === "PENDING" ? `
          <a href="#" data-bio-del="APPROVE">Approve &amp; Purge</a>
          <a href="#" data-bio-del="REJECT" class="del">Reject</a>
        ` : esc(dr.processed_at || "-")}
      </td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No biometric deletion requests.</td></tr>`;

  $("#bioCorrectionsTable tbody").innerHTML = (d.corrections || []).length ? d.corrections.map((l) => `
    <tr>
      <td>${esc(l.created_at)}</td>
      <td><b>${esc(l.actor_role)}</b> (${esc(l.actor_label)})</td>
      <td class="mono">${esc(l.action)}</td>
      <td class="wrap-text">${esc(l.details)}</td>
    </tr>`).join("") : `<tr><td colspan="4" class="muted">No attendance corrections or manual overrides recorded yet.</td></tr>`;

  $("#bioAuditTable tbody").innerHTML = (d.audit_logs || []).length ? d.audit_logs.map((l) => `
    <tr>
      <td>${esc(l.created_at)}</td>
      <td><b>${esc(l.actor_role)}</b> (${esc(l.actor_label)})</td>
      <td class="mono">${esc(l.action)}</td>
      <td class="wrap-text">${esc(l.details)}</td>
    </tr>`).join("") : `<tr><td colspan="4" class="muted">No audit logs recorded yet.</td></tr>`;
}

$("#bioRefreshBtn").addEventListener("click", loadBiometricsTab);
$("#bioSession").addEventListener("change", loadBiometricsTab);
$("#bioClass").addEventListener("change", loadBiometricsTab);
$("#bioSection").addEventListener("change", loadBiometricsTab);

$("#bioSaveSettingsBtn").addEventListener("click", async () => {
  try {
    await api("/admin/settings/biometric", {
      method: "PUT",
      body: {
        biometric_attendance_enabled: $("#bioEnabledChk").checked,
        biometric_retention_days: +$("#bioRetentionDays").value,
        biometric_match_threshold: +$("#bioThreshold").value,
      },
    });
    flash("Biometric policy settings saved");
    loadBiometricsTab();
  } catch (err) { failed(err); }
});

$("#bioPurgeBtn").addEventListener("click", async () => {
  if (!confirm("Purge all expired biometric templates now?")) return;
  try {
    const res = await api("/admin/biometric/purge-expired", { method: "POST" });
    flash(`Purged ${res.purged} expired biometric profile(s)`);
    loadBiometricsTab();
  } catch (err) { failed(err); }
});

$("#bioDeletionTable").addEventListener("click", async (e) => {
  const a = e.target.closest("[data-bio-del]");
  if (!a) return;
  e.preventDefault();
  const id = +a.closest("tr").dataset.drid;
  const action = a.dataset.bioDel;
  const notes = prompt(`Optional admin notes for ${action}:`) || "";
  try {
    await api(`/admin/biometric/deletion-requests/${id}/process`, {
      method: "POST",
      body: { action, notes },
    });
    flash(`Deletion request ${action === "APPROVE" ? "approved & purged" : "rejected"}`);
    loadBiometricsTab();
  } catch (err) { failed(err); }
});

let bioInspectSessionId = null;

async function inspectBioSession(sessionId) {
  bioInspectSessionId = sessionId;
  try {
    const payload = await api(`/admin/attendance-sessions/${sessionId}`);
    const ses = payload.session;
    $("#bioSessionDetailTitle").textContent = `${ses.class_name} · ${ses.section_name} · ${ses.subject_name} (${ses.session_code})`;
    $("#bioSessionDetailMeta").textContent = `Teacher: ${ses.teacher_name} · Date: ${niceDate(ses.attendance_date)} · Status: ${ses.status} · Present ${ses.present_count} / ${ses.total_students}`;
    $("#bioSessionDetailTable tbody").innerHTML = (payload.students || []).map((st) => `
      <tr data-stuid="${st.student_id}">
        <td class="mono">${esc(st.roll)}</td>
        <td><b>${esc(st.name)}</b></td>
        <td>${st.face_registered ? `<span class="pill active">Registered</span>` : `<span class="pill stopped">Not Registered</span>`}</td>
        <td><span class="pill ${esc(st.status.toLowerCase())}">${esc(st.status)}</span></td>
        <td>${esc(st.verification_method || "-")}</td>
        <td class="acts">
          <button type="button" class="btn small outline" data-adm-verify="Present">Present</button>
          <button type="button" class="btn small light" data-adm-verify="Late">Late</button>
          <button type="button" class="btn small red-outline" data-adm-verify="Absent">Absent</button>
        </td>
      </tr>`).join("") || `<tr><td colspan="6" class="muted">No students in this session.</td></tr>`;
    $("#bioSessionDetailBox").hidden = false;
  } catch (err) { failed(err); }
}

$("#bioSessionsTable").addEventListener("click", (e) => {
  const a = e.target.closest("[data-bio-open]");
  if (!a) return;
  e.preventDefault();
  inspectBioSession(+a.dataset.bioOpen);
});

$("#bioSessionDetailClose").addEventListener("click", () => {
  $("#bioSessionDetailBox").hidden = true;
  bioInspectSessionId = null;
});

$("#bioSessionDetailTable").addEventListener("click", async (e) => {
  const btn = e.target.closest("[data-adm-verify]");
  if (!btn || !bioInspectSessionId) return;
  const studentId = +btn.closest("tr").dataset.stuid;
  const status = btn.dataset.admVerify;
  try {
    await api(`/admin/attendance-sessions/${bioInspectSessionId}/manual-verify`, {
      method: "POST",
      body: { student_id: studentId, status, remarks: "Admin manual verification/correction" },
    });
    flash(`Marked student as ${status}`);
    await inspectBioSession(bioInspectSessionId);
    loadBiometricsTab();
  } catch (err) { failed(err); }
});
