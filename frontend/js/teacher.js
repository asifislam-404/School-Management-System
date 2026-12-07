// Teacher Portal: dashboard, assigned classes/sections/subjects, section attendance & marks entry

let teacherProfile = null;
let myAssignments = [];
let myClassSections = [];
let myCourses = [];
let myPermissions = { can_edit_attendance: false, can_edit_marks: true };
let allExaminations = [];
let taEditMode = false;

function failed(err) {
  if (err.status === 401) location.replace("login.html?as=teacher");
  else flash(err.message, false);
}

async function doLogout() {
  await api("/teacher/logout", { method: "POST" }).catch(() => {});
  location.href = "login.html?as=teacher";
}
$("#logoutTop").addEventListener("click", doLogout);
$("#logoutSide").addEventListener("click", doLogout);
$("#sideToggle").addEventListener("click", () => $("#teacherNav").classList.toggle("open"));

Promise.all([api("/teacher/me"), api("/teacher/examinations"), api("/teacher/courses").catch(() => [])])
  .then(([meData, exams, courses]) => {
    teacherProfile = meData.teacher;
    myAssignments = meData.assignments || [];
    myClassSections = meData.class_sections || [];
    myCourses = courses || [];
    myPermissions = meData.permissions || myPermissions;
    allExaminations = exams || [];

    $("#tHeaderName").textContent = teacherProfile.name;
    $("#tHeaderCode").textContent = teacherProfile.teacher_code;
    $("#sideTeacherName").textContent = teacherProfile.name;
    $("#sideTeacherRole").textContent = `${teacherProfile.teacher_code} · ${teacherProfile.designation}`;
    document.title = `${teacherProfile.name} | Teacher Portal`;

    initCascades();
    openTab(location.hash.slice(1));
  })
  .catch(() => location.replace("login.html?as=teacher"));

const TABS = {
  dashboard: renderDashboard,
  classes: renderMyClasses,
  sections: renderMySections,
  subjects: renderMySubjects,
  "face-attendance": initFaceAttendanceTab,
  attendance: initAttendanceTab,
  "attendance-reports": loadTeacherAttendanceReport,
  marks: initMarksTab,
  students: initStudentsTab,
  profile: renderProfile,
  password: () => {},
};

let tfaPollTimer = null;
let tfaCountdownTimer = null;
let tfaRemainingSec = 0;
let tfaActiveSessionId = null;
let tfaLivePayload = null;
let tfaStatusFilter = "ALL";
let tCourseCdTimer = null;
let tDashPollTimer = null;

function fmtLocalClock(isoStr, fallback) {
  if (isoStr) {
    const d = new Date(isoStr);
    if (!isNaN(d.getTime())) {
      return d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit", hour12: true });
    }
  }
  return fallback || "-";
}

function stopCourseCardCountdown() {
  if (tCourseCdTimer) {
    clearInterval(tCourseCdTimer);
    tCourseCdTimer = null;
  }
}

function stopTeacherDashPolling() {
  if (tDashPollTimer) {
    clearInterval(tDashPollTimer);
    tDashPollTimer = null;
  }
}

function startTeacherDashPolling() {
  stopTeacherDashPolling();
  tDashPollTimer = setInterval(() => {
    const dash = $("#tab-dashboard");
    const faceTab = $("#tab-face-attendance");
    if ((dash && !dash.hidden) || (faceTab && !faceTab.hidden)) {
      refreshTeacherCourses();
    } else {
      stopTeacherDashPolling();
    }
  }, 4000);
}

function startCourseCardCountdown() {
  stopCourseCardCountdown();
  const hasActive = myCourses.some((c) => c.active_session && c.active_session.status === "ACTIVE");
  if (!hasActive) return;
  tCourseCdTimer = setInterval(() => {
    let anyLeft = false;
    $$("[data-course-cd]").forEach((el) => {
      let sec = Math.max(0, Number(el.dataset.courseCd || 0) - 1);
      el.dataset.courseCd = String(sec);
      el.textContent = `Remaining: ${fmtCountdown(sec)}`;
      if (sec > 0) anyLeft = true;
    });
    if (!anyLeft) {
      stopCourseCardCountdown();
      refreshTeacherCourses();
    }
  }, 1000);
}

function stopTfaPolling() {
  if (tfaPollTimer) {
    clearInterval(tfaPollTimer);
    tfaPollTimer = null;
  }
  if (tfaCountdownTimer) {
    clearInterval(tfaCountdownTimer);
    tfaCountdownTimer = null;
  }
}

function fmtCountdown(sec) {
  const s = Math.max(0, Number(sec) || 0);
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${two(m)}:${two(r)}`;
}

function isFaceMethod(m) {
  return m === "FACE" || m === "FACE_RECOGNITION";
}

function openTab(name) {
  if (!TABS[name]) name = "dashboard";
  if (name !== "face-attendance") stopTfaPolling();
  if (name !== "dashboard" && name !== "face-attendance") {
    stopCourseCardCountdown();
    stopTeacherDashPolling();
  }
  $$(".tab").forEach((t) => (t.hidden = t.id !== "tab-" + name));
  $$("#teacherNav a").forEach((a) => a.classList.toggle("on", a.dataset.tab === name));
  $("#teacherNav").classList.remove("open");
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
  TABS[name]();
}
$$("#teacherNav a").forEach((a) => a.addEventListener("click", (e) => {
  e.preventDefault();
  openTab(a.dataset.tab);
}));

// ----- Unique helper extractors from assignments -----
function uniqueSessions() {
  const map = new Map();
  myClassSections.forEach((x) => map.set(x.academic_session_id, { id: x.academic_session_id, name: x.session_name }));
  myAssignments.forEach((x) => map.set(x.academic_session_id, { id: x.academic_session_id, name: x.session_name }));
  return [...map.values()];
}

function classesForSession(sesId) {
  const map = new Map();
  myClassSections.filter((x) => String(x.academic_session_id) === String(sesId))
    .forEach((x) => map.set(x.class_id, { id: x.class_id, code: x.class_code, name: x.class_name }));
  myAssignments.filter((x) => String(x.academic_session_id) === String(sesId))
    .forEach((x) => map.set(x.class_id, { id: x.class_id, code: x.class_code, name: x.class_name }));
  return [...map.values()].sort((a, b) => a.code - b.code);
}

function sectionsForSessionClass(sesId, classId) {
  const map = new Map();
  myClassSections.filter((x) => String(x.academic_session_id) === String(sesId) && String(x.class_id) === String(classId))
    .forEach((x) => map.set(x.section_id, { id: x.section_id, code: x.section_code, name: x.section_name }));
  myAssignments.filter((x) => String(x.academic_session_id) === String(sesId) && String(x.class_id) === String(classId))
    .forEach((x) => map.set(x.section_id, { id: x.section_id, code: x.section_code, name: x.section_name }));
  return [...map.values()].sort((a, b) => a.code - b.code);
}

function subjectsForSelection(sesId, classId, secId) {
  const map = new Map();
  myAssignments.filter((x) =>
    String(x.academic_session_id) === String(sesId) &&
    String(x.class_id) === String(classId) &&
    String(x.section_id) === String(secId)
  ).forEach((x) => map.set(x.subject_id, { id: x.subject_id, name: x.subject_name }));
  return [...map.values()];
}

function setupCascade(sesSel, clsSel, secSel, subSel, { optionalSubject = false, onReady = null } = {}) {
  const sessions = uniqueSessions();
  sesSel.innerHTML = sessions.length
    ? sessions.map((s) => `<option value="${s.id}">${esc(s.name)}</option>`).join("")
    : `<option value="">No assigned sessions</option>`;

  const updateClasses = () => {
    const classes = classesForSession(sesSel.value);
    clsSel.innerHTML = classes.length
      ? classes.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("")
      : `<option value="">No assigned classes</option>`;
    updateSections();
  };

  const updateSections = () => {
    const secs = sectionsForSessionClass(sesSel.value, clsSel.value);
    secSel.innerHTML = secs.length
      ? secs.map((s) => `<option value="${s.id}">${esc(s.name)}</option>`).join("")
      : `<option value="">No assigned sections</option>`;
    updateSubjects();
  };

  const updateSubjects = () => {
    if (subSel) {
      const subs = subjectsForSelection(sesSel.value, clsSel.value, secSel.value);
      let html = optionalSubject ? `<option value="">Daily Section Attendance</option>` : "";
      html += subs.map((s) => `<option value="${s.id}">${esc(s.name)}</option>`).join("");
      if (!optionalSubject && !subs.length) html = `<option value="">No assigned subjects</option>`;
      subSel.innerHTML = html;
    }
    if (onReady) onReady();
  };

  sesSel.addEventListener("change", updateClasses);
  clsSel.addEventListener("change", updateSections);
  secSel.addEventListener("change", updateSubjects);
  updateClasses();
}

function initCascades() {
  if (!$("#taDate").value) $("#taDate").value = new Date().toISOString().slice(0, 10);
  if (!$("#tfaDate").value) $("#tfaDate").value = new Date().toISOString().slice(0, 10);
  setupCascade($("#taSession"), $("#taClass"), $("#taSection"), $("#taSubject"), { optionalSubject: true });
  setupCascade($("#trSession"), $("#trClass"), $("#trSection"), $("#trSubject"), { optionalSubject: true });
  setupCascade($("#tfaSession"), $("#tfaClass"), $("#tfaSection"), $("#tfaSubject"), { optionalSubject: false });
  setupCascade($("#tmSession"), $("#tmClass"), $("#tmSection"), $("#tmSubject"), {
    optionalSubject: false,
    onReady: refreshExamDropdown,
  });
  $("#tmSession").addEventListener("change", refreshExamDropdown);
  $("#tmExamType").addEventListener("change", refreshExamDropdown);
  setupCascade($("#tsSession"), $("#tsClass"), $("#tsSection"), null);
}

function refreshExamDropdown() {
  const sesId = $("#tmSession").value;
  const type = $("#tmExamType").value;
  const list = allExaminations.filter((e) =>
    (!sesId || String(e.academic_session_id) === String(sesId)) &&
    (!type || e.exam_type === type)
  );
  $("#tmExam").innerHTML = list.length
    ? list.map((e) => `<option value="${e.id}">${esc(e.name)} (${esc(e.exam_type)}, Max ${e.max_marks})</option>`).join("")
    : `<option value="">No matching examinations</option>`;
}

function renderTeacherCourseCards(containerSelector) {
  const box = $(containerSelector);
  if (!box) return;
  if (!myCourses.length) {
    box.innerHTML = `<p class="muted">No courses have been assigned to you yet. Please contact Admin.</p>`;
    return;
  }
  const timerOpts = Array.from({ length: 20 }, (_, i) => i + 1)
    .map((m) => `<option value="${m}"${m === 10 ? " selected" : ""}>${m} min</option>`)
    .join("");

  box.innerHTML = myCourses.map((c) => {
    const act = c.active_session;
    const isAct = act && act.status === "ACTIVE";
    const isPaused = act && act.status === "PAUSED";
    const isLive = isAct || isPaused;
    const statusBadge = isAct
      ? `<span class="pill active">ACTIVE</span>`
      : isPaused
        ? `<span class="pill paused">PAUSED</span>`
        : `<span class="pill stopped">INACTIVE</span>`;
    return `
      <article class="course-card ${isAct ? "is-active" : ""}" data-course-key="${c.academic_session_id}-${c.class_id}-${c.section_id}-${c.subject_id}">
        <div class="course-card-head">
          <div>
            <h3>${esc(c.subject_name)}${c.subject_code ? ` <small class="mono muted">(${esc(c.subject_code)})</small>` : ""}</h3>
            <div class="course-card-meta">${esc(c.class_name)} &middot; ${esc(c.section_name)} &middot; ${esc(c.session_name)}</div>
          </div>
          ${statusBadge}
        </div>
        <div class="course-card-stats">
          <span>Enrolled: <b>${c.enrolled_students || 0}</b></span>
          ${isLive ? `
            <span>Face Verified: <b>${act.face_verified_count || 0}</b> / ${act.total_students || c.enrolled_students || 0}</span>
            <span>Present: <b>${act.present_count || 0}</b></span>
            <span>Expires: <b>${esc(fmtLocalClock(act.expires_at_iso, act.expires_at))}</b></span>
            <span class="mono" data-course-cd="${act.remaining_seconds || 0}">${isAct ? `Remaining: ${fmtCountdown(act.remaining_seconds || 0)}` : `Paused (${fmtCountdown(act.remaining_seconds || 0)})`}</span>
          ` : `
            <span>${c.latest_session ? `Last Session: ${niceDate(c.latest_session.attendance_date)} (${esc(c.latest_session.status)}, ${c.latest_session.present_count}/${c.latest_session.total_students} Present)` : "No face session started yet"}</span>
          `}
        </div>
        <div class="course-card-actions">
          ${isLive ? `
            <button type="button" class="btn small" data-cc-live="${act.id}">Open Live View</button>
            <button type="button" class="btn small red" data-cc-stop="${act.id}">Close Attendance</button>
            <button type="button" class="btn small outline" data-cc-manual data-ses="${c.academic_session_id}" data-cls="${c.class_id}" data-sec="${c.section_id}" data-sub="${c.subject_id}">Manual Attendance</button>
          ` : `
            <select class="cc-dur" aria-label="Timer duration">${timerOpts}</select>
            <button type="button" class="btn small" data-cc-start data-ses="${c.academic_session_id}" data-cls="${c.class_id}" data-sec="${c.section_id}" data-sub="${c.subject_id}">Start Face Attendance</button>
            <button type="button" class="btn small outline" data-cc-manual data-ses="${c.academic_session_id}" data-cls="${c.class_id}" data-sec="${c.section_id}" data-sub="${c.subject_id}">Manual Attendance</button>
            <button type="button" class="btn small light" data-cc-history data-ses="${c.academic_session_id}" data-cls="${c.class_id}" data-sec="${c.section_id}" data-sub="${c.subject_id}">History</button>
          `}
        </div>
      </article>`;
  }).join("");
  startCourseCardCountdown();
}

async function refreshTeacherCourses() {
  try {
    myCourses = await api("/teacher/courses");
    renderTeacherCourseCards("#tDashCourseCards");
    renderTeacherCourseCards("#tfaCourseCards");
  } catch (_) {}
}

function selectCourseInAttendanceTab(ses, cls, sec, sub) {
  $("#taSession").value = ses;
  $("#taSession").dispatchEvent(new Event("change"));
  $("#taClass").value = cls;
  $("#taClass").dispatchEvent(new Event("change"));
  $("#taSection").value = sec;
  $("#taSection").dispatchEvent(new Event("change"));
  if (sub) $("#taSubject").value = sub;
}

function selectCourseInFaceTab(ses, cls, sec, sub) {
  $("#tfaSession").value = ses;
  $("#tfaSession").dispatchEvent(new Event("change"));
  $("#tfaClass").value = cls;
  $("#tfaClass").dispatchEvent(new Event("change"));
  $("#tfaSection").value = sec;
  $("#tfaSection").dispatchEvent(new Event("change"));
  if (sub) $("#tfaSubject").value = sub;
}

async function handleCourseCardClick(e) {
  const startBtn = e.target.closest("[data-cc-start]");
  if (startBtn) {
    const card = startBtn.closest(".course-card");
    const dur = Number($(".cc-dur", card)?.value || 10);
    const dt = ($("#tfaDate") && $("#tfaDate").value) || new Date().toISOString().slice(0, 10);
    startBtn.disabled = true;
    try {
      const payload = await api("/teacher/attendance-sessions/start", {
        method: "POST",
        body: {
          academic_session_id: +startBtn.dataset.ses,
          class_id: +startBtn.dataset.cls,
          section_id: +startBtn.dataset.sec,
          subject_id: +startBtn.dataset.sub,
          attendance_date: dt,
          duration_minutes: dur,
        },
      });
      flash(`Face Attendance started (${dur} min timer)`);
      selectCourseInFaceTab(startBtn.dataset.ses, startBtn.dataset.cls, startBtn.dataset.sec, startBtn.dataset.sub);
      await refreshTeacherCourses();
      openTab("face-attendance");
      renderLiveAttendancePayload(payload);
      loadTeacherAttendanceSessions();
    } catch (err) {
      failed(err);
    } finally {
      startBtn.disabled = false;
    }
    return;
  }

  const liveBtn = e.target.closest("[data-cc-live]");
  if (liveBtn) {
    const sid = +liveBtn.dataset.ccLive;
    openTab("face-attendance");
    loadLiveAttendanceSession(sid);
    return;
  }

  const stopBtn = e.target.closest("[data-cc-stop]");
  if (stopBtn) {
    const sid = +stopBtn.dataset.ccStop;
    if (!confirm("Close this course face attendance session? Students will no longer be able to scan their faces.")) return;
    try {
      const payload = await api(`/teacher/attendance-sessions/${sid}/stop`, { method: "POST" });
      flash("Attendance session closed");
      await refreshTeacherCourses();
      if (!$("#tab-face-attendance").hidden) {
        renderLiveAttendancePayload(payload);
        loadTeacherAttendanceSessions();
      }
    } catch (err) { failed(err); }
    return;
  }

  const manBtn = e.target.closest("[data-cc-manual]");
  if (manBtn) {
    selectCourseInAttendanceTab(manBtn.dataset.ses, manBtn.dataset.cls, manBtn.dataset.sec, manBtn.dataset.sub);
    openTab("attendance");
    loadAttendanceSheet();
    return;
  }

  const histBtn = e.target.closest("[data-cc-history]");
  if (histBtn) {
    selectCourseInAttendanceTab(histBtn.dataset.ses, histBtn.dataset.cls, histBtn.dataset.sec, histBtn.dataset.sub);
    openTab("attendance");
    $("#taForm").hidden = true;
    loadAttendanceHistory();
    loadAttendanceEditHistory();
  }
}

$("#tDashCourseCards").addEventListener("click", handleCourseCardClick);
$("#tfaCourseCards").addEventListener("click", handleCourseCardClick);
$("#tDashRefreshCoursesBtn").addEventListener("click", refreshTeacherCourses);
$("#tfaCoursesRefreshBtn").addEventListener("click", refreshTeacherCourses);

// ----- Dashboard -----
function renderDashboard() {
  const t = teacherProfile;
  $("#tSummaryCard").innerHTML = `
    <div class="id-pic" aria-hidden="true">${esc(initials(t.name))}</div>
    <div class="id-main">
      <h1>${esc(t.name)}</h1>
      <p>${esc(t.designation)} &middot; Primary Subject: ${esc(t.subject)}</p>
      <p class="rollno">Teacher ID: <b>${esc(t.teacher_code)}</b></p>
    </div>
    <div class="id-last">
      <small>Assigned Courses</small>
      <b>${myAssignments.length}</b>
      <span>${myClassSections.length} section(s)</span>
    </div>`;

  const uniqueCls = new Set(myClassSections.map((x) => `${x.academic_session_id}-${x.class_id}`));
  const activeCount = myCourses.filter((c) => c.active_session && c.active_session.status === "ACTIVE").length;
  $("#tStats").innerHTML = `
    <div class="stat-card"><small>Assigned Classes</small><b>${uniqueCls.size}</b></div>
    <div class="stat-card"><small>Assigned Sections</small><b>${myClassSections.length}</b></div>
    <div class="stat-card"><small>Assigned Courses</small><b>${myAssignments.length}</b></div>
    <div class="stat-card"><small>Active Face Sessions</small><b>${activeCount}</b></div>`;

  renderTeacherCourseCards("#tDashCourseCards");
  refreshTeacherCourses();
  startTeacherDashPolling();

  $("#tDashAssignTable tbody").innerHTML = myAssignments.length ? myAssignments.map((a) => `
    <tr>
      <td>${esc(a.session_name)}</td>
      <td><b>${esc(a.class_name)}</b></td>
      <td>${esc(a.section_name)}</td>
      <td>${esc(a.subject_name)}</td>
      <td>${a.is_class_teacher ? `<span class="pill active">Class Teacher</span>` : "Subject Teacher"}</td>
      <td class="acts">
        <a href="#" data-go="face" data-ses="${a.academic_session_id}" data-cls="${a.class_id}" data-sec="${a.section_id}" data-sub="${a.subject_id}">Face Attendance</a>
        <a href="#" data-go="attendance" data-ses="${a.academic_session_id}" data-cls="${a.class_id}" data-sec="${a.section_id}" data-sub="${a.subject_id}">Manual Attendance</a>
        <a href="#" data-go="marks" data-ses="${a.academic_session_id}" data-cls="${a.class_id}" data-sec="${a.section_id}" data-sub="${a.subject_id}">Enter Marks</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No classes or subjects have been assigned to you yet. Please contact Admin.</td></tr>`;
}

$("#tDashAssignTable").addEventListener("click", (e) => {
  const a = e.target.closest("[data-go]");
  if (!a) return;
  e.preventDefault();
  if (a.dataset.go === "face") {
    selectCourseInFaceTab(a.dataset.ses, a.dataset.cls, a.dataset.sec, a.dataset.sub);
    openTab("face-attendance");
  } else if (a.dataset.go === "attendance") {
    selectCourseInAttendanceTab(a.dataset.ses, a.dataset.cls, a.dataset.sec, a.dataset.sub);
    openTab("attendance");
    loadAttendanceSheet();
  } else if (a.dataset.go === "marks") {
    $("#tmSession").value = a.dataset.ses;
    $("#tmSession").dispatchEvent(new Event("change"));
    $("#tmClass").value = a.dataset.cls;
    $("#tmClass").dispatchEvent(new Event("change"));
    $("#tmSection").value = a.dataset.sec;
    $("#tmSection").dispatchEvent(new Event("change"));
    $("#tmSubject").value = a.dataset.sub;
    openTab("marks");
  }
});

function renderMyClasses() {
  const grouped = new Map();
  myClassSections.forEach((x) => {
    const key = `${x.academic_session_id}-${x.class_id}`;
    if (!grouped.has(key)) {
      grouped.set(key, { session: x.session_name, className: x.class_name, sections: [], students: 0 });
    }
    const g = grouped.get(key);
    g.sections.push(x.section_name);
    g.students += x.student_count || 0;
  });
  const rows = [...grouped.values()];
  $("#tClassesTable tbody").innerHTML = rows.length ? rows.map((r) => `
    <tr>
      <td>${esc(r.session)}</td>
      <td><b>${esc(r.className)}</b></td>
      <td>${r.sections.map((s) => esc(s)).join(", ")}</td>
      <td>${r.students}</td>
    </tr>`).join("") : `<tr><td colspan="4" class="muted">No assigned classes.</td></tr>`;
}

function renderMySections() {
  $("#tSectionsTable tbody").innerHTML = myClassSections.length ? myClassSections.map((s) => `
    <tr>
      <td>${esc(s.session_name)}</td>
      <td><b>${esc(s.class_name)}</b></td>
      <td>${esc(s.section_name)}</td>
      <td>${s.is_class_teacher ? `<span class="pill active">Class Teacher</span>` : "Assigned Teacher"}</td>
      <td>${s.student_count}</td>
      <td class="acts">
        <a href="#" data-sec-go="students" data-ses="${s.academic_session_id}" data-cls="${s.class_id}" data-sec="${s.section_id}">Students</a>
        <a href="#" data-sec-go="attendance" data-ses="${s.academic_session_id}" data-cls="${s.class_id}" data-sec="${s.section_id}">Attendance</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No assigned sections.</td></tr>`;
}

$("#tSectionsTable").addEventListener("click", (e) => {
  const a = e.target.closest("[data-sec-go]");
  if (!a) return;
  e.preventDefault();
  if (a.dataset.secGo === "students") {
    $("#tsSession").value = a.dataset.ses;
    $("#tsSession").dispatchEvent(new Event("change"));
    $("#tsClass").value = a.dataset.cls;
    $("#tsClass").dispatchEvent(new Event("change"));
    $("#tsSection").value = a.dataset.sec;
    openTab("students");
    loadSectionStudents();
  } else {
    $("#taSession").value = a.dataset.ses;
    $("#taSession").dispatchEvent(new Event("change"));
    $("#taClass").value = a.dataset.cls;
    $("#taClass").dispatchEvent(new Event("change"));
    $("#taSection").value = a.dataset.sec;
    $("#taSection").dispatchEvent(new Event("change"));
    openTab("attendance");
    loadAttendanceSheet();
  }
});

function renderMySubjects() {
  $("#tSubjectsTable tbody").innerHTML = myAssignments.length ? myAssignments.map((a) => `
    <tr>
      <td>${esc(a.session_name)}</td>
      <td>${esc(a.class_name)}</td>
      <td>${esc(a.section_name)}</td>
      <td><b>${esc(a.subject_name)}</b></td>
      <td class="acts">
        <a href="#" data-sub-marks data-ses="${a.academic_session_id}" data-cls="${a.class_id}" data-sec="${a.section_id}" data-sub="${a.subject_id}">Marks Entry</a>
      </td>
    </tr>`).join("") : `<tr><td colspan="5" class="muted">No assigned subjects.</td></tr>`;
}

$("#tSubjectsTable").addEventListener("click", (e) => {
  const a = e.target.closest("[data-sub-marks]");
  if (!a) return;
  e.preventDefault();
  $("#tmSession").value = a.dataset.ses;
  $("#tmSession").dispatchEvent(new Event("change"));
  $("#tmClass").value = a.dataset.cls;
  $("#tmClass").dispatchEvent(new Event("change"));
  $("#tmSection").value = a.dataset.sec;
  $("#tmSection").dispatchEvent(new Event("change"));
  $("#tmSubject").value = a.dataset.sub;
  openTab("marks");
});

// ----- Attendance -----
function initAttendanceTab() {
  if ($("#taClass").value && $("#taSection").value) {
    loadAttendanceHistory();
    loadAttendanceEditHistory();
  }
}

async function loadAttendanceSheet() {
  const ses = $("#taSession").value;
  const cls = $("#taClass").value;
  const sec = $("#taSection").value;
  const sub = $("#taSubject").value;
  const dt = $("#taDate").value;
  if (!ses || !cls || !sec || !dt) {
    $("#taForm").hidden = true;
    return flash("Please select Session, Class, Section and Date", false);
  }
  const q = new URLSearchParams({ session_id: ses, class_id: cls, section_id: sec, date: dt });
  if (sub) q.set("subject_id", sub);
  let d;
  try { d = await api("/teacher/attendance?" + q); } catch (err) { return failed(err); }

  const clsName = $("#taClass option:checked")?.textContent || "";
  const secName = $("#taSection option:checked")?.textContent || "";
  $("#taFormTitle").textContent = `${clsName} — ${secName} (${niceDate(dt)})`;

  taEditMode = d.already_submitted;
  const canEdit = d.can_edit_attendance;
  if (d.already_submitted && !canEdit) {
    $("#taNotice").innerHTML = `<div class="warn">Attendance has already been submitted for this section and date. Editing previously submitted attendance is disabled by Admin.</div>`;
    $("#taSubmitBtn").disabled = true;
    $("#taSubmitBtn").textContent = "Already Submitted";
  } else if (d.already_submitted && canEdit) {
    $("#taNotice").innerHTML = `<div class="info-box">Existing attendance loaded (including any face-verified entries). Saving will update statuses as MANUAL and record edit history.</div>`;
    $("#taSubmitBtn").disabled = false;
    $("#taSubmitBtn").textContent = "Save Attendance";
  } else {
    $("#taNotice").innerHTML = "";
    $("#taSubmitBtn").disabled = false;
    $("#taSubmitBtn").textContent = "Save Attendance";
  }

  const students = d.students || [];
  $("#taTable tbody").innerHTML = students.length ? students.map((st) => {
    const cur = st.status || "Present";
    const mInfo = st.submitted
      ? `${isFaceMethod(st.verification_method) ? `<span class="pill active">FACE</span>` : `<span class="pill leave">MANUAL</span>`} <small class="muted">${esc(st.verified_at || "")}</small>`
      : `<span class="muted">Not marked</span>`;
    return `<tr data-sid="${st.student_id}">
      <td class="mono">${esc(st.roll)}</td>
      <td class="mono">${two(st.class_roll)}</td>
      <td><b>${esc(st.name)}</b></td>
      <td>${mInfo}</td>
      <td>
        <div class="att-radios">
          ${["Present", "Absent", "Late", "Leave"].map((opt) => `
            <label class="att-opt ${cur === opt ? "on-" + opt : ""}">
              <input type="radio" name="att-${st.student_id}" value="${opt}" ${cur === opt ? "checked" : ""} ${(d.already_submitted && !canEdit) ? "disabled" : ""}> ${opt}
            </label>`).join("")}
        </div>
      </td>
      <td><input type="text" class="att-rem" value="${esc(st.remarks)}" placeholder="Optional note" style="margin:0;" ${(d.already_submitted && !canEdit) ? "disabled" : ""}></td>
    </tr>`;
  }).join("") : `<tr><td colspan="6" class="muted">No students enrolled in this section.</td></tr>`;

  $("#taForm").hidden = false;
  loadAttendanceHistory();
  loadAttendanceEditHistory();
}

$("#taLoadBtn").addEventListener("click", loadAttendanceSheet);
$("#taGoFaceBtn").addEventListener("click", () => {
  $("#tfaSession").value = $("#taSession").value;
  $("#tfaSession").dispatchEvent(new Event("change"));
  $("#tfaClass").value = $("#taClass").value;
  $("#tfaClass").dispatchEvent(new Event("change"));
  $("#tfaSection").value = $("#taSection").value;
  $("#tfaSection").dispatchEvent(new Event("change"));
  if ($("#taSubject").value) $("#tfaSubject").value = $("#taSubject").value;
  if ($("#taDate").value) $("#tfaDate").value = $("#taDate").value;
  openTab("face-attendance");
});

$("#taTable").addEventListener("change", (e) => {
  if (e.target.type === "radio") {
    const row = e.target.closest("tr");
    $$(".att-opt", row).forEach((lbl) => { lbl.className = "att-opt"; });
    e.target.closest(".att-opt").classList.add("on-" + e.target.value);
  }
});

$("#taMarkAllPresent").addEventListener("click", () => {
  $$("#taTable tbody tr[data-sid]").forEach((row) => {
    const rad = $('input[type="radio"][value="Present"]', row);
    if (rad && !rad.disabled) {
      rad.checked = true;
      $$(".att-opt", row).forEach((lbl) => { lbl.className = "att-opt"; });
      rad.closest(".att-opt").classList.add("on-Present");
    }
  });
});

$("#taForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const records = $$("#taTable tbody tr[data-sid]").map((row) => ({
    student_id: +row.dataset.sid,
    status: $('input[type="radio"]:checked', row).value,
    remarks: $(".att-rem", row).value,
  }));
  if (!records.length) return flash("No students to submit", false);

  const body = {
    academic_session_id: +$("#taSession").value,
    class_id: +$("#taClass").value,
    section_id: +$("#taSection").value,
    subject_id: Number($("#taSubject").value || 0),
    attendance_date: $("#taDate").value,
    records,
  };
  try {
    await api("/teacher/attendance", { method: taEditMode ? "PUT" : "POST", body });
    flash(taEditMode ? "Attendance updated successfully" : "Attendance submitted successfully");
    loadAttendanceSheet();
  } catch (err) { failed(err); }
});

async function loadAttendanceHistory() {
  const ses = $("#taSession").value;
  const cls = $("#taClass").value;
  const sec = $("#taSection").value;
  if (!ses || !cls || !sec) return;
  const q = new URLSearchParams({ session_id: ses, class_id: cls, section_id: sec, history: "1" });
  if ($("#taSubject").value) q.set("subject_id", $("#taSubject").value);
  let list;
  try { list = await api("/teacher/attendance?" + q); } catch (err) { return; }
  $("#taHistoryTable tbody").innerHTML = list.length ? list.map((r) => `
    <tr>
      <td>${niceDate(r.attendance_date)}</td>
      <td>${esc(r.class_name)}</td>
      <td>${esc(r.section_name)}</td>
      <td class="mono">${esc(r.student_roll)}</td>
      <td><b>${esc(r.student_name)}</b></td>
      <td>${esc(r.subject_name)}</td>
      <td><span class="pill ${esc(r.status.toLowerCase())}">${esc(r.status)}</span></td>
      <td>${isFaceMethod(r.verification_method) ? `<span class="pill active">FACE</span>` : `<span class="pill stopped">MANUAL</span>`}</td>
      <td>${esc(r.attendance_time) || "-"}</td>
      <td>${esc(r.remarks) || "-"}</td>
    </tr>`).join("") : `<tr><td colspan="10" class="muted">No attendance records yet for this section.</td></tr>`;
}
$("#taHistoryBtn").addEventListener("click", loadAttendanceHistory);

async function loadAttendanceEditHistory() {
  const ses = $("#taSession").value;
  const cls = $("#taClass").value;
  const sec = $("#taSection").value;
  const sub = $("#taSubject").value;
  if (!ses || !cls || !sec) return;
  const q = new URLSearchParams({ session_id: ses, class_id: cls, section_id: sec });
  if (sub) q.set("subject_id", sub);
  let list;
  try {
    list = await api(`/teacher/attendance/edit-history?` + q);
  } catch (err) { return; }
  $("#taEditHistoryTable tbody").innerHTML = list.length ? list.map((h) => `
    <tr>
      <td>${esc(h.edited_at)}</td>
      <td>${niceDate(h.attendance_date)}</td>
      <td class="mono">${esc(h.student_roll)}</td>
      <td><b>${esc(h.student_name)}</b></td>
      <td>${esc(h.previous_status || "-")} &rarr; <b>${esc(h.new_status)}</b></td>
      <td>${esc(h.previous_method || "-")} &rarr; <b>${esc(h.new_method)}</b></td>
      <td>${esc(h.remarks) || "-"}</td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No attendance edits recorded yet for this section.</td></tr>`;
}
$("#taEditHistBtn").addEventListener("click", loadAttendanceEditHistory);

// ----- Marks Entry -----
function initMarksTab() {
  refreshExamDropdown();
}

$("#tmLoadBtn").addEventListener("click", loadMarksSheet);

async function loadMarksSheet() {
  const ses = $("#tmSession").value;
  const cls = $("#tmClass").value;
  const sec = $("#tmSection").value;
  const sub = $("#tmSubject").value;
  const examId = $("#tmExam").value;
  if (!ses || !cls || !sec || !sub || !examId) {
    return flash("Please select Session, Class, Section, Subject and Examination", false);
  }
  const q = new URLSearchParams({ session_id: ses, class_id: cls, section_id: sec, subject_id: sub, examination_id: examId });
  let d;
  try { d = await api("/teacher/marks?" + q); } catch (err) { return failed(err); }

  const ex = d.examination;
  $("#tmTitle").textContent = `${ex.name} (${ex.exam_type}) — ${$("#tmClass option:checked").textContent} ${$("#tmSection option:checked").textContent}`;
  $("#tmSubtitle").textContent = `Subject: ${$("#tmSubject option:checked").textContent} · Maximum Marks: ${ex.max_marks}`;

  const students = d.students || [];
  $("#tmTable tbody").innerHTML = students.length ? students.map((st) => `
    <tr data-sid="${st.student_id}" data-max="${ex.max_marks}">
      <td class="mono">${esc(st.roll)}</td>
      <td class="mono">${two(st.class_roll)}</td>
      <td><b>${esc(st.name)}</b></td>
      <td><input type="number" step="0.5" min="0" max="${ex.max_marks}" class="mk-val" value="${st.obtained_marks !== null && st.obtained_marks !== undefined ? st.obtained_marks : ""}" style="max-width:110px;margin:0;" required></td>
      <td class="mk-pct">${st.obtained_marks !== null && st.obtained_marks !== undefined ? st.percentage + "%" : "-"}</td>
      <td class="mk-gr">${st.grade ? gradeTag(st.grade) : "-"}</td>
      <td><input type="text" class="mk-rem" value="${esc(st.remarks)}" placeholder="Optional remarks" style="margin:0;"></td>
    </tr>`).join("") : `<tr><td colspan="7" class="muted">No students enrolled in this section.</td></tr>`;

  $("#tmForm").hidden = false;
}

$("#tmTable").addEventListener("input", (e) => {
  if (!e.target.classList.contains("mk-val")) return;
  const row = e.target.closest("tr");
  const max = +row.dataset.max || 100;
  const val = e.target.value;
  if (val === "") {
    $(".mk-pct", row).textContent = "-";
    $(".mk-gr", row).textContent = "-";
    return;
  }
  const num = Number(val);
  if (num < 0 || num > max) {
    $(".mk-pct", row).textContent = "Invalid";
    $(".mk-gr", row).innerHTML = `<span class="gr fail">Err</span>`;
    return;
  }
  const pct = Math.round((num * 100 / max) * 100) / 100;
  $(".mk-pct", row).textContent = pct + "%";
  $(".mk-gr", row).innerHTML = gradeTag(gradeFor(Math.round(pct)));
});

$("#tmForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const rows = $$("#tmTable tbody tr[data-sid]");
  if (!rows.length) return;
  const marks = [];
  for (const row of rows) {
    const val = $(".mk-val", row).value;
    const max = +row.dataset.max || 100;
    const num = Number(val);
    if (val === "" || isNaN(num) || num < 0 || num > max) {
      return flash(`Marks must be between 0 and ${max}`, false);
    }
    marks.push({
      student_id: +row.dataset.sid,
      obtained_marks: num,
      remarks: $(".mk-rem", row).value,
    });
  }
  try {
    await api("/teacher/marks", {
      method: "POST",
      body: {
        academic_session_id: +$("#tmSession").value,
        class_id: +$("#tmClass").value,
        section_id: +$("#tmSection").value,
        subject_id: +$("#tmSubject").value,
        examination_id: +$("#tmExam").value,
        marks,
      },
    });
    flash("Examination marks saved successfully");
    loadMarksSheet();
  } catch (err) { failed(err); }
});

// ----- Student List -----
function initStudentsTab() {
  if ($("#tsClass").value && $("#tsSection").value) loadSectionStudents();
}

async function loadSectionStudents() {
  const ses = $("#tsSession").value;
  const cls = $("#tsClass").value;
  const sec = $("#tsSection").value;
  if (!ses || !cls || !sec) return;
  let list;
  try {
    list = await api(`/teacher/students?session_id=${ses}&class_id=${cls}&section_id=${sec}`);
  } catch (err) { return failed(err); }
  $("#tsTable tbody").innerHTML = list.length ? list.map((s) => `
    <tr>
      <td class="mono">${esc(s.roll)}</td>
      <td class="mono">${two(s.class_roll)}</td>
      <td><b>${esc(s.name)}</b></td>
      <td>${esc(s.father_name) || "-"}</td>
      <td>${esc(s.phone) || "-"}</td>
      <td>${s.blood_group ? `<span class="blood">${esc(s.blood_group)}</span>` : "-"}</td>
    </tr>`).join("") : `<tr><td colspan="6" class="muted">No students enrolled in this section.</td></tr>`;
}
$("#tsLoadBtn").addEventListener("click", loadSectionStudents);

// ----- Profile & Password -----
function renderProfile() {
  const t = teacherProfile;
  $("#tProfileBox").innerHTML = `
    <h2>Teacher Profile</h2>
    <table class="facts">
      <tr><th>Teacher ID</th><td class="mono"><b>${esc(t.teacher_code)}</b></td></tr>
      <tr><th>Full Name</th><td>${esc(t.name)}</td></tr>
      <tr><th>Designation</th><td>${esc(t.designation)}</td></tr>
      <tr><th>Primary Subject</th><td>${esc(t.subject)}</td></tr>
      <tr><th>Qualification</th><td>${esc(t.qualification) || "-"}</td></tr>
      <tr><th>Email</th><td>${esc(t.email) || "-"}</td></tr>
      <tr><th>Phone</th><td>${esc(t.phone) || "-"}</td></tr>
      <tr><th>Account Status</th><td><span class="pill ${t.is_active ? "active" : "inactive"}">${t.is_active ? "Active" : "Inactive"}</span></td></tr>
    </table>`;
}

$("#tPwForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  if ($("#tPwNew").value !== $("#tPwNew2").value) {
    return say($("#tPwMsg"), "New passwords do not match.", false);
  }
  try {
    await api("/teacher/password", {
      method: "POST",
      body: { current: $("#tPwOld").value, new: $("#tPwNew").value },
    });
    e.target.reset();
    say($("#tPwMsg"), "Password changed successfully.", true);
  } catch (err) {
    say($("#tPwMsg"), err.message, false);
  }
});

// ----- Face Recognition Attendance Sessions -----
function initFaceAttendanceTab() {
  renderTeacherCourseCards("#tfaCourseCards");
  refreshTeacherCourses();
  startTeacherDashPolling();
  loadTeacherAttendanceSessions();
  if (tfaActiveSessionId) {
    loadLiveAttendanceSession(tfaActiveSessionId);
  }
}

function sessionStatusPill(st) {
  return `<span class="pill ${esc(String(st || "").toLowerCase())}">${esc(st)}</span>`;
}

function startTfaPolling(sessionId, status) {
  stopTfaPolling();
  tfaPollTimer = setInterval(() => {
    if ($("#tab-face-attendance").hidden) return stopTfaPolling();
    loadLiveAttendanceSession(sessionId, true);
  }, 3000);
  if (status === "ACTIVE") {
    tfaCountdownTimer = setInterval(() => {
      if ($("#tab-face-attendance").hidden) return stopTfaPolling();
      if (tfaRemainingSec > 0) {
        tfaRemainingSec--;
        updateTfaCountdownEl();
      }
      if (tfaRemainingSec <= 0) {
        loadLiveAttendanceSession(sessionId, true);
      }
    }, 1000);
  }
}

function updateTfaCountdownEl() {
  const el = $("#tfaCountdown");
  if (!el || !tfaLivePayload || !tfaLivePayload.session) return;
  const st = tfaLivePayload.session.status;
  if (st === "ACTIVE") {
    el.className = "pill active mono";
    el.textContent = `Remaining: ${fmtCountdown(tfaRemainingSec)}`;
  } else if (st === "PAUSED") {
    el.className = "pill paused mono";
    el.textContent = `Paused (${fmtCountdown(tfaRemainingSec)})`;
  } else if (st === "EXPIRED") {
    el.className = "pill expired mono";
    el.textContent = "Timer Expired";
  } else {
    el.className = "pill stopped mono";
    el.textContent = "Stopped";
  }
  const remCard = $("#tfaRemStat");
  if (remCard) {
    remCard.textContent = (st === "ACTIVE" || st === "PAUSED") ? fmtCountdown(tfaRemainingSec) : st;
  }
}

async function loadTeacherAttendanceSessions() {
  let list;
  try {
    list = await api("/teacher/attendance-sessions");
  } catch (err) {
    return failed(err);
  }
  $("#tfaSessionsTable tbody").innerHTML = list.length ? list.map((s) => `
    <tr data-sid="${s.id}">
      <td class="mono">${esc(s.session_code)}</td>
      <td>${niceDate(s.attendance_date)}</td>
      <td><b>${esc(s.class_name)}</b></td>
      <td>${esc(s.section_name)}</td>
      <td>${esc(s.subject_name)}</td>
      <td>${sessionStatusPill(s.status)}</td>
      <td><b>${s.present_count}</b> / ${s.total_students}</td>
      <td class="acts"><a href="#" data-open-session="${s.id}">Open Live View</a></td>
    </tr>`).join("") : `<tr><td colspan="8" class="muted">No attendance sessions started yet.</td></tr>`;

  if (!tfaActiveSessionId) {
    const active = list.find((x) => x.status === "ACTIVE" || x.status === "PAUSED");
    if (active) loadLiveAttendanceSession(active.id);
  }
}

$("#tfaSessionsRefreshBtn").addEventListener("click", loadTeacherAttendanceSessions);

$("#tfaSessionsTable").addEventListener("click", (e) => {
  const a = e.target.closest("[data-open-session]");
  if (!a) return;
  e.preventDefault();
  loadLiveAttendanceSession(+a.dataset.openSession);
});

$("#tfaManualJumpBtn").addEventListener("click", () => {
  $("#taSession").value = $("#tfaSession").value;
  $("#taSession").dispatchEvent(new Event("change"));
  $("#taClass").value = $("#tfaClass").value;
  $("#taClass").dispatchEvent(new Event("change"));
  $("#taSection").value = $("#tfaSection").value;
  $("#taSection").dispatchEvent(new Event("change"));
  if ($("#tfaSubject").value) $("#taSubject").value = $("#tfaSubject").value;
  if ($("#tfaDate").value) $("#taDate").value = $("#tfaDate").value;
  openTab("attendance");
  loadAttendanceSheet();
});

$("#tfaStartBtn").addEventListener("click", async () => {
  const ses = +$("#tfaSession").value;
  const cls = +$("#tfaClass").value;
  const sec = +$("#tfaSection").value;
  const sub = Number($("#tfaSubject").value || 0);
  const dt = $("#tfaDate").value;
  const durationMinutes = Number($("#tfaDuration").value || 10);
  if (!ses || !cls || !sec || !sub) {
    return flash("Please select Academic Session, Class, Section and Assigned Course", false);
  }
  try {
    const payload = await api("/teacher/attendance-sessions/start", {
      method: "POST",
      body: {
        academic_session_id: ses,
        class_id: cls,
        section_id: sec,
        subject_id: sub,
        attendance_date: dt,
        duration_minutes: durationMinutes,
      },
    });
    flash(`Face Attendance started (${durationMinutes} min timer)`);
    renderLiveAttendancePayload(payload);
    loadTeacherAttendanceSessions();
    refreshTeacherCourses();
  } catch (err) {
    failed(err);
  }
});

async function loadLiveAttendanceSession(sessionId, silent = false) {
  try {
    const payload = await api(`/teacher/attendance-sessions/${sessionId}/live`);
    renderLiveAttendancePayload(payload);
  } catch (err) {
    if (!silent) failed(err);
  }
}

function renderLiveAttendancePayload(payload) {
  if (!payload || !payload.session) return;
  tfaLivePayload = payload;
  const ses = payload.session;
  tfaActiveSessionId = ses.id;

  $("#tfaLiveBox").hidden = false;
  $("#tfaTitle").textContent = `${ses.class_name} · ${ses.section_name} · ${ses.subject_name}`;
  $("#tfaMeta").textContent = `Session Code: ${ses.session_code} · Date: ${niceDate(ses.attendance_date)} · Timer: ${ses.duration_minutes || 10} min · Started: ${fmtLocalClock(ses.start_time_iso, ses.start_time)} · Expires: ${fmtLocalClock(ses.expires_at_iso, ses.expires_at)}`;
  $("#tfaStatusBadge").innerHTML = sessionStatusPill(ses.status);

  const isActive = ses.status === "ACTIVE";
  const isPaused = ses.status === "PAUSED";
  tfaRemainingSec = Number(ses.remaining_seconds || 0);
  updateTfaCountdownEl();

  $("#tfaPauseBtn").hidden = !isActive;
  $("#tfaResumeBtn").hidden = !isPaused;
  $("#tfaStopBtn").hidden = !(isActive || isPaused);

  if (isActive || isPaused) startTfaPolling(ses.id, ses.status);
  else stopTfaPolling();

  $("#tfaStats").innerHTML = `
    <div class="stat-card"><small>Total Students</small><b>${ses.total_students}</b></div>
    <div class="stat-card"><small>Face Verified</small><b>${ses.face_verified_count || 0}</b></div>
    <div class="stat-card"><small>Not Submitted</small><b>${ses.not_submitted_count || 0}</b></div>
    <div class="stat-card"><small>Present Students</small><b>${ses.present_count + (ses.late_count || 0)}</b></div>
    <div class="stat-card red"><small>Absent Students</small><b>${ses.absent_count}</b></div>
    <div class="stat-card"><small>Remaining Time</small><b id="tfaRemStat">${isActive || isPaused ? fmtCountdown(tfaRemainingSec) : esc(ses.status)}</b></div>`;

  renderLiveAttendanceRows();
}

function renderLiveAttendanceRows() {
  if (!tfaLivePayload) return;
  const students = tfaLivePayload.students || [];
  const filtered = students.filter((st) => {
    if (tfaStatusFilter === "ALL") return true;
    if (tfaStatusFilter === "Present") return st.status === "Present" || st.status === "Late";
    return st.status === tfaStatusFilter;
  });

  $("#tfaLiveTable tbody").innerHTML = filtered.length ? filtered.map((st) => {
    const methodBadge = isFaceMethod(st.verification_method)
      ? `<span class="pill active">FACE</span>`
      : st.verification_method === "AUTO_EXPIRED"
        ? `<span class="pill absent">AUTO EXPIRED</span>`
        : st.verification_method
          ? `<span class="pill leave">MANUAL</span>`
          : "-";
    return `<tr data-stuid="${st.student_id}">
      <td class="mono">${esc(st.roll)}</td>
      <td class="mono">${two(st.class_roll)}</td>
      <td><b>${esc(st.name)}</b></td>
      <td>${st.face_registered ? `<span class="pill active">Registered</span>` : `<span class="pill stopped">Not Registered</span>`}</td>
      <td>${sessionStatusPill(st.status)}</td>
      <td>${methodBadge}</td>
      <td>${esc(st.verified_at) || "-"}</td>
      <td class="acts">
        ${st.status === "Pending" || myPermissions.can_edit_attendance ? `
          <button type="button" class="btn small outline" data-mverify="Present">Present</button>
          <button type="button" class="btn small red-outline" data-mverify="Absent">Absent</button>
        ` : `<span class="muted">Recorded</span>`}
      </td>
    </tr>`;
  }).join("") : `<tr><td colspan="8" class="muted">No students match this filter.</td></tr>`;
}

$("#tfaFilterPills").addEventListener("click", (e) => {
  const btn = e.target.closest("[data-tfa-filter]");
  if (!btn) return;
  tfaStatusFilter = btn.dataset.tfaFilter;
  $$("#tfaFilterPills button").forEach((b) => b.classList.toggle("on", b === btn));
  renderLiveAttendanceRows();
});

$("#tfaRefreshBtn").addEventListener("click", () => {
  if (tfaActiveSessionId) loadLiveAttendanceSession(tfaActiveSessionId);
});

async function changeTfaSessionState(action) {
  if (!tfaActiveSessionId) return;
  try {
    const payload = await api(`/teacher/attendance-sessions/${tfaActiveSessionId}/${action}`, { method: "POST" });
    flash(`Attendance session ${action === "stop" ? "closed" : action + "d"}`);
    renderLiveAttendancePayload(payload);
    loadTeacherAttendanceSessions();
    refreshTeacherCourses();
  } catch (err) {
    failed(err);
  }
}
$("#tfaPauseBtn").addEventListener("click", () => changeTfaSessionState("pause"));
$("#tfaResumeBtn").addEventListener("click", () => changeTfaSessionState("resume"));
$("#tfaStopBtn").addEventListener("click", () => {
  if (confirm("Stop this attendance session? Students will no longer be able to scan their faces.")) {
    changeTfaSessionState("stop");
  }
});

$("#tfaLiveTable").addEventListener("click", async (e) => {
  const btn = e.target.closest("[data-mverify]");
  if (!btn || !tfaActiveSessionId) return;
  const stuId = +btn.closest("tr").dataset.stuid;
  const status = btn.dataset.mverify;
  try {
    const payload = await api(`/teacher/attendance-sessions/${tfaActiveSessionId}/manual-verify`, {
      method: "POST",
      body: { student_id: stuId, status, remarks: "Verified manually by teacher" },
    });
    flash(`Marked student as ${status}`);
    renderLiveAttendancePayload(payload);
    loadTeacherAttendanceSessions();
    refreshTeacherCourses();
  } catch (err) {
    failed(err);
  }
});

// ----- Teacher Attendance Reports -----
async function loadTeacherAttendanceReport() {
  const ses = $("#trSession").value;
  const cls = $("#trClass").value;
  const sec = $("#trSection").value;
  const sub = $("#trSubject").value;
  if (!ses || !cls || !sec) {
    $("#trStats").innerHTML = "";
    $("#trTable tbody").innerHTML = `<tr><td colspan="11" class="muted">No assigned class/section available.</td></tr>`;
    return;
  }
  const q = new URLSearchParams({ session_id: ses, class_id: cls, section_id: sec });
  if (sub) q.set("subject_id", sub);
  if ($("#trFrom").value) q.set("from", $("#trFrom").value);
  if ($("#trTo").value) q.set("to", $("#trTo").value);

  let d;
  try {
    d = await api("/teacher/attendance/reports?" + q);
  } catch (err) {
    return failed(err);
  }
  const sum = d.summary || {};
  $("#trStats").innerHTML = `
    <div class="stat-card"><small>Students</small><b>${sum.total_students || 0}</b></div>
    <div class="stat-card"><small>Total Records</small><b>${sum.total_records || 0}</b></div>
    <div class="stat-card"><small>Present</small><b>${sum.total_present || 0}</b></div>
    <div class="stat-card red"><small>Absent</small><b>${sum.total_absent || 0}</b></div>
    <div class="stat-card"><small>Face Verified</small><b>${sum.face_verified || 0}</b></div>
    <div class="stat-card"><small>Attendance %</small><b>${(sum.percentage || 0).toFixed(1)}%</b></div>`;

  const rows = d.students || [];
  lastTeacherReportRows = rows;
  $("#trTable tbody").innerHTML = rows.length ? rows.map((r) => `
    <tr>
      <td class="mono">${esc(r.roll)}</td>
      <td class="mono">${two(r.class_roll)}</td>
      <td><b>${esc(r.name)}</b></td>
      <td>${r.total_classes}</td>
      <td>${r.total_present}</td>
      <td>${r.total_absent}</td>
      <td>${r.total_late}</td>
      <td>${r.total_leave}</td>
      <td>${r.face_verified}</td>
      <td>${r.manual_verified}</td>
      <td><b>${r.attendance_percentage.toFixed(1)}%</b></td>
    </tr>`).join("") : `<tr><td colspan="11" class="muted">No students enrolled in this section.</td></tr>`;
}
let lastTeacherReportRows = [];
$("#trLoadBtn").addEventListener("click", loadTeacherAttendanceReport);
$("#trExportBtn").addEventListener("click", () => {
  if (!lastTeacherReportRows.length) return flash("Generate a report first", false);
  const header = ["Roll", "Class Roll", "Student Name", "Total", "Present", "Absent", "Late", "Leave", "Face Verified", "Manual Verified", "Attendance %"];
  const lines = [header.join(",")].concat(lastTeacherReportRows.map((r) => [
    r.roll, r.class_roll, `"${String(r.name || "").replace(/"/g, '""')}"`,
    r.total_classes, r.total_present, r.total_absent, r.total_late, r.total_leave,
    r.face_verified, r.manual_verified, r.attendance_percentage.toFixed(1),
  ].join(",")));
  const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "teacher-attendance-report.csv";
  a.click();
  URL.revokeObjectURL(url);
});
