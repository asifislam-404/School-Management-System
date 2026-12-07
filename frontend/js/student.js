// student corner: dashboard, face registration, face attendance, attendance history, results, profile & password

let stuData = null;
let faceStatus = null;
let studentCoursesList = [];
let selectedCourseSessionId = null;
let sessionsList = [];
let regStream = null;
let attStream = null;

function stopAllStudentCameras() {
  if (window.FaceBiometrics) {
    window.FaceBiometrics.stopCamera(regStream, $("#faceRegVideo"));
    window.FaceBiometrics.stopCamera(attStream, $("#faceAttVideo"));
  }
  regStream = null;
  attStream = null;
}

async function doLogout() {
  stopAllStudentCameras();
  await api("/student/logout", { method: "POST" }).catch(() => {});
  location.href = "login.html";
}
$("#logout").addEventListener("click", doLogout);
$("#logoutSide").addEventListener("click", doLogout);
$("#sideToggle").addEventListener("click", () => $("#studentNav").classList.toggle("open"));

Promise.all([
  api("/student/me"),
  api("/sessions").catch(() => []),
  api("/student/face/status").catch(() => null),
  api("/student/courses").catch(() => null),
])
  .then(([data, sessions, fStatus, coursesRes]) => {
    stuData = data;
    sessionsList = sessions || [];
    faceStatus = fStatus;
    studentCoursesList = (coursesRes && coursesRes.courses) || [];
    $("#studentShell").hidden = false;
    $("#sideStuName").textContent = data.student.name;
    $("#sideStuClass").textContent = `${data.student.class_name || ("Class " + data.student.class)} · ${data.student.section_name || ("Section " + two(data.student.section))}`;
    document.title = `${data.student.name} | Terasree Kali Narayan Institution`;
    renderShell();
    renderCourseBars("#dashCourseList", studentCoursesList);
    openTab(location.hash.slice(1));
  })
  .catch(() => location.replace("login.html"));

const TABS = {
  dashboard: () => { stopAllStudentCameras(); renderFaceStatusCard(); refreshDashboardAttendance(); refreshStudentCourses(); startStuSessionPolling(); },
  "face-register": () => { stopAllStudentCameras(); stopStuSessionPolling(); refreshFaceStatusUI(); },
  "give-attendance": () => { stopAllStudentCameras(); loadActiveAttendanceSession(); startStuSessionPolling(); },
  attendance: () => { stopAllStudentCameras(); stopStuSessionPolling(); loadStudentAttendance("attSummaryBox", "attRecentTable"); },
  history: () => { stopAllStudentCameras(); stopStuSessionPolling(); loadStudentAttendance("histSummaryBox", "histTable", true); },
  results: () => { stopAllStudentCameras(); stopStuSessionPolling(); },
  profile: () => { stopAllStudentCameras(); stopStuSessionPolling(); },
  password: () => { stopAllStudentCameras(); stopStuSessionPolling(); },
};

function openTab(name) {
  if (!TABS[name]) name = "dashboard";
  $$(".tab", $("#me")).forEach((t) => (t.hidden = t.id !== "tab-" + name));
  $$("#studentNav a").forEach((a) => a.classList.toggle("on", a.dataset.tab === name));
  $("#studentNav").classList.remove("open");
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
  TABS[name]();
}
$$("#studentNav a").forEach((a) => a.addEventListener("click", (e) => {
  e.preventDefault();
  openTab(a.dataset.tab);
}));

function attBadge(status) {
  return `<span class="pill ${esc(String(status).toLowerCase())}">${esc(status)}</span>`;
}

function methodLabel(m) {
  if (m === "FACE" || m === "FACE_RECOGNITION") return `<span class="pill active">FACE</span>`;
  if (m === "AUTO_EXPIRED") return `<span class="pill absent">Auto-Absent (Expired)</span>`;
  if (m === "MANUAL_ADMIN") return `<span class="pill leave">MANUAL (Admin)</span>`;
  return `<span class="pill stopped">MANUAL</span>`;
}

function fmtRemTime(sec) {
  const s = Math.max(0, Number(sec) || 0);
  return `${two(Math.floor(s / 60))}:${two(s % 60)}`;
}

function fmtLocalClock(isoStr, fallback) {
  if (isoStr) {
    const d = new Date(isoStr);
    if (!isNaN(d.getTime())) {
      return d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit", hour12: true });
    }
  }
  return fallback || "-";
}

let stuCountdownTimer = null;
let stuSessionPollTimer = null;
function stopStuCountdown() {
  if (stuCountdownTimer) {
    clearInterval(stuCountdownTimer);
    stuCountdownTimer = null;
  }
}
function stopStuSessionPolling() {
  if (stuSessionPollTimer) {
    clearInterval(stuSessionPollTimer);
    stuSessionPollTimer = null;
  }
}
function startStuSessionPolling() {
  stopStuSessionPolling();
  stuSessionPollTimer = setInterval(() => {
    const dashTab = $("#tab-dashboard");
    const giveTab = $("#tab-give-attendance");
    if (dashTab && !dashTab.hidden) {
      refreshStudentCourses();
    } else if (giveTab && !giveTab.hidden) {
      loadActiveAttendanceSession();
    } else if ((!dashTab || dashTab.hidden) && (!giveTab || giveTab.hidden)) {
      stopStuSessionPolling();
    }
  }, 3000);
}

document.addEventListener("visibilitychange", () => {
  if (!document.hidden && stuData) {
    const dashTab = $("#tab-dashboard");
    const giveTab = $("#tab-give-attendance");
    if (dashTab && !dashTab.hidden) refreshStudentCourses();
    else if (giveTab && !giveTab.hidden) loadActiveAttendanceSession();
  }
});

function consentBadge(st) {
  const s = String(st || "NONE").toLowerCase();
  return `<span class="pill ${esc(s)}">${esc(st || "NONE")}</span>`;
}

function renderSummaryCards(sum) {
  return `
    <div class="stat-grid">
      <div class="stat-card"><small>Total Classes</small><b>${sum.total_classes || 0}</b></div>
      <div class="stat-card"><small>Total Present</small><b>${sum.total_present || 0}</b></div>
      <div class="stat-card red"><small>Total Absent</small><b>${sum.total_absent || 0}</b></div>
      <div class="stat-card"><small>Attendance %</small><b>${(sum.attendance_percentage || 0).toFixed(1)}%</b></div>
    </div>`;
}

function renderAttendanceRows(records) {
  if (!records || !records.length) {
    return `<tr><td colspan="7" class="muted">No attendance records have been recorded for you yet.</td></tr>`;
  }
  return records.map((r) => `
    <tr>
      <td>${niceDate(r.attendance_date)}</td>
      <td>${esc(r.class_name)}</td>
      <td>${esc(r.section_name)}</td>
      <td>${esc(r.subject_name) || "Daily Attendance"}</td>
      <td>${attBadge(r.status)}</td>
      <td>${methodLabel(r.verification_method)}</td>
      <td>${esc(r.remarks) || "-"}</td>
    </tr>`).join("");
}

function renderExamMarksSection(marks) {
  if (!marks || !marks.length) {
    return `<p class="muted">No class test, quiz, assignment, midterm or final examination marks entered yet.</p>`;
  }
  return `
    <div class="table-scroll">
      <table class="list">
        <thead><tr><th>Session</th><th>Examination</th><th>Type</th><th>Subject</th><th>Marks</th><th>%</th><th>Grade</th><th>Point</th></tr></thead>
        <tbody>
          ${marks.map((m) => `
            <tr>
              <td>${esc(m.session_name)}</td>
              <td><b>${esc(m.examination_name)}</b></td>
              <td>${esc(m.exam_type)}</td>
              <td>${esc(m.subject_name)}</td>
              <td><b>${m.obtained_marks}</b> / ${m.max_marks}</td>
              <td>${m.percentage}%</td>
              <td>${gradeTag(m.grade)}</td>
              <td>${m.grade_point.toFixed(2)}</td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>`;
}

function renderFaceStatusCard() {
  const box = $("#dashFaceStatus");
  if (!box) return;
  const fs = faceStatus || {};
  box.innerHTML = `
    <div class="panel-top">
      <h2>Face Recognition Attendance Status</h2>
      <div style="display:flex;gap:8px;flex-wrap:wrap;">
        <button class="btn small outline" type="button" data-jump-btn="face-register">${fs.registered ? "Update / Manage Face" : "Register My Face"}</button>
        <button class="btn small" type="button" data-jump-btn="give-attendance">Give Attendance</button>
        <button class="btn small red-outline" type="button" id="dashDelBioBtn">Delete Face Data</button>
      </div>
    </div>
    <div id="dashActiveSessionBanner" style="margin-bottom:10px;"></div>
    <table class="facts">
      <tr><th>Face Registration Status</th><td>${fs.registered ? `<span class="pill active">Registered</span>` : `<span class="pill stopped">Not Registered (Optional)</span>`}</td></tr>
      <tr><th>Consent Status</th><td>${consentBadge(fs.consent_status || "NONE")}</td></tr>
      <tr><th>Registration Date</th><td>${fs.registration_date ? esc(fs.registration_date) : "-"}</td></tr>
    </table>
    <p class="tiny" style="margin-top:8px;">Biometric registration is completely optional. You may always use manual teacher verification.</p>`;

  $$("[data-jump-btn]", box).forEach((btn) => {
    btn.addEventListener("click", () => openTab(btn.dataset.jumpBtn));
  });
  const delBtn = $("#dashDelBioBtn", box);
  if (delBtn) {
    delBtn.addEventListener("click", () => {
      openTab("face-register");
      const target = $("#faceDeleteReason");
      if (target) {
        target.scrollIntoView({ behavior: "smooth", block: "center" });
        target.focus();
      }
    });
  }
}

function renderShell() {
  const { student: s, results, examination_marks: examMarks, attendance_summary: attSum, recent_attendance: recentAtt, default_password } = stuData;
  const age = s.date_of_birth ? Math.floor((Date.now() - new Date(s.date_of_birth)) / 31557600000) : null;
  const last = results[0];

  const history = results.length > 1 ? `
    <section class="panel no-print" style="margin-top:20px;">
      <h2>GPA in each term exam</h2>
      <table class="plain">
        <thead><tr><th>Exam</th><th>GPA</th><th>Grade</th><th>Position</th><th style="width:40%"></th></tr></thead>
        <tbody>
          ${[...results].reverse().map((r) => `
            <tr>
              <td>${esc(r.exam)} <small class="muted">(${esc(r.held)})</small></td>
              <td><b>${r.gpa.toFixed(2)}</b></td>
              <td>${gradeTag(r.grade)}</td>
              <td>${r.position ? nth(r.position) : "-"}</td>
              <td><div class="meter"><span style="width:${(r.gpa / 5) * 100}%"></span></div></td>
            </tr>`).join("")}
        </tbody>
      </table>
    </section>` : "";

  const sesOpts = `<option value="">All sessions</option>` +
    sessionsList.map((x) => `<option value="${x.id}"${x.id === s.academic_session_id ? " selected" : ""}>${esc(x.name)}</option>`).join("");

  $("#me").innerHTML = `
    ${default_password ? `<p class="warn no-print">You are still using your roll number as password. Anyone who knows your roll can see your marks &ndash; <a href="#password" data-jump="password">change it now</a>.</p>` : ""}

    <!-- Dashboard -->
    <section class="tab" id="tab-dashboard">
      <section class="panel idcard">
        <div class="id-pic" aria-hidden="true">${esc(initials(s.name))}</div>
        <div class="id-main">
          <h1>${esc(s.name)}</h1>
          <p>${esc(s.class_name || ("Class " + s.class))} &middot; ${esc(s.section_name || ("Section " + two(s.section)))} &middot; Roll ${two(s.class_roll)}</p>
          <p class="rollno">Roll no. <b>${esc(s.roll)}</b>${s.session_name ? ` &middot; Session <b>${esc(s.session_name)}</b>` : ""}</p>
        </div>
        ${last ? `
        <div class="id-last">
          <small>Last exam (${esc(last.exam)})</small>
          <b>GPA ${last.gpa.toFixed(2)}</b>
          <span>${last.position ? nth(last.position) + " in class" : ""}</span>
        </div>` : ""}
      </section>

      <div id="dashAttSummary">${renderSummaryCards(attSum)}</div>

      <section class="panel" id="dashCoursesPanel">
        <div class="panel-top">
          <h2>My Courses &amp; Individual Attendance</h2>
          <button class="btn small light" type="button" id="dashRefreshCoursesBtn">Refresh</button>
        </div>
        <p class="tiny">Face attendance is activated separately by each course teacher. You can submit attendance only for an active course.</p>
        <div class="course-bar-list" id="dashCourseList"></div>
      </section>

      <section class="panel" id="dashFaceStatus"></section>

      <div class="pgrid">
        <section class="panel flush">
          <div class="pad" style="padding-bottom:10px;display:flex;justify-content:space-between;align-items:center;">
            <h2 style="margin:0;">Recent Attendance</h2>
            <a href="#attendance" data-jump="attendance">View all &raquo;</a>
          </div>
          <div class="table-scroll">
            <table class="list">
              <thead><tr><th>Date</th><th>Class</th><th>Section</th><th>Subject</th><th>Status</th><th>Method</th><th>Remarks</th></tr></thead>
              <tbody id="dashRecentAttBody">${renderAttendanceRows((recentAtt || []).slice(0, 6))}</tbody>
            </table>
          </div>
        </section>

        <section class="panel">
          <div class="panel-top">
            <h2>Latest Marksheet</h2>
            <a href="#results" data-jump="results">Full results &raquo;</a>
          </div>
          <div id="dashSheet"></div>
        </section>
      </div>
    </section>

    <!-- Register My Face -->
    <section class="tab" id="tab-face-register" hidden>
      <section class="panel">
        <div class="panel-top">
          <h2>Register My Face</h2>
          <button class="btn small light" type="button" id="faceStatusRefreshBtn">Refresh Status</button>
        </div>
        <div id="faceStatusSummary"></div>
      </section>

      <section class="panel">
        <h3>Biometric Privacy Notice</h3>
        <div class="info-box">
          <ul style="margin:0;padding-left:18px;">
            <li><b>Optional Enrollment:</b> Face recognition attendance is completely optional. You can always ask your teacher to record your attendance manually without any penalty.</li>
            <li><b>How Data Is Collected &amp; Stored:</b> Your live camera preview stays strictly inside your browser. Only an encrypted mathematical face embedding (128-number vector) is stored in the database and linked to your authenticated student account.</li>
            <li><b>Protection &amp; Access Control:</b> Templates are encrypted at rest with AES-256-GCM, never exposed via public APIs, and matched strictly against your own student account.</li>
            <li><b>Your Control &amp; Deletion:</b> You may update your face, withdraw consent, or permanently delete your biometric data at any time below.</li>
          </ul>
        </div>

        <form id="faceRegisterForm" class="form">
          <label class="check">
            <input type="checkbox" id="faceConsentChk">
            <span>I have read the biometric privacy notice and consent to registering my encrypted face embedding for attendance verification.</span>
          </label>

          <div class="bio-cam-wrap">
            <video id="faceRegVideo" autoplay muted playsinline></video>
            <canvas id="faceRegCanvas"></canvas>
          </div>
          <div class="bio-actions">
            <button class="btn outline" type="button" id="faceRegStartCam">1. Start Camera Preview</button>
            <button class="btn" type="submit" id="faceRegCaptureBtn" disabled>2. Detect &amp; Register My Face</button>
            <button class="btn small light" type="button" id="faceRegStopCam" hidden>Stop Camera</button>
          </div>
          <p class="msg" id="faceRegMsg" role="status"></p>
        </form>
      </section>

      <section class="panel">
        <h3>Manage, Withdraw Consent &amp; Delete Biometric Data</h3>
        <p class="tiny">You can permanently delete your registered face template immediately, withdraw consent, or submit an office deletion request.</p>
        <div class="row2">
          <label>Reason for deletion (optional)
            <input type="text" id="faceDeleteReason" placeholder="e.g. Prefer manual attendance">
          </label>
          <div style="display:flex;gap:10px;align-items:end;flex-wrap:wrap;padding-bottom:10px;">
            <button class="btn small red" type="button" id="faceDeleteNowBtn">Delete My Registered Face</button>
            <button class="btn small outline" type="button" id="faceWithdrawBtn">Withdraw Consent</button>
            <button class="btn small red-outline" type="button" id="faceDeleteReqBtn">Request Biometric Data Deletion</button>
          </div>
        </div>
        <p class="msg" id="facePrivacyMsg" role="status"></p>
      </section>
    </section>

    <!-- Give Attendance -->
    <section class="tab" id="tab-give-attendance" hidden>
      <section class="panel">
        <div class="panel-top">
          <h2>Give Course Face Attendance</h2>
          <button class="btn small light" type="button" id="checkSessionBtn">Refresh Courses</button>
        </div>
        <div id="giveAttCourseList" class="course-bar-list" style="margin-bottom:14px;"></div>
        <div id="activeSessionBanner"></div>
        <div id="faceScanArea" hidden>
          <div class="bio-cam-wrap">
            <video id="faceAttVideo" autoplay muted playsinline></video>
            <canvas id="faceAttCanvas"></canvas>
          </div>
          <div class="bio-actions">
            <button class="btn" type="button" id="scanFaceBtn">SCAN MY FACE</button>
            <button class="btn small light" type="button" id="stopAttCamBtn" hidden>Stop Camera</button>
          </div>
          <p class="msg" id="faceAttMsg" role="status"></p>
          <p class="tiny">Note: Basic webcam face detection cannot guarantee hardware-grade liveness against all spoofing attempts. If face scan fails or camera is unavailable, ask your teacher for Manual Verification.</p>
        </div>
        <div class="info-box" style="margin-top:14px;">
          <b>Non-Biometric Alternative:</b> If you have not registered your face, cannot use a camera, or face verification fails, please inform your teacher so they can verify your attendance manually. You are never automatically marked absent if face verification fails.
        </div>
      </section>
    </section>

    <!-- My Attendance -->
    <section class="tab" id="tab-attendance" hidden>
      <div class="panel">
        <div class="panel-top">
          <h2>My Attendance (${esc(s.class_name || ("Class " + s.class))} &middot; ${esc(s.section_name || ("Section " + two(s.section)))})</h2>
          <button class="btn small light" type="button" id="refreshMyAtt">Refresh</button>
        </div>
        <p class="tiny">Showing only your own attendance records for your assigned class and section.</p>
      </div>
      <div id="attSummaryBox">${renderSummaryCards(attSum)}</div>
      <div class="panel flush">
        <h2 class="pad">Attendance Records</h2>
        <div class="table-scroll">
          <table class="list" id="attRecentTable">
            <thead><tr><th>Attendance Date</th><th>Class</th><th>Section</th><th>Subject</th><th>Status</th><th>Verification Method</th><th>Remarks</th></tr></thead>
            <tbody>${renderAttendanceRows(recentAtt)}</tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Attendance History -->
    <section class="tab" id="tab-history" hidden>
      <div class="filters panel">
        <label>Academic Session
          <select id="histSession">${sesOpts}</select>
        </label>
        <label>From Date
          <input type="date" id="histFrom">
        </label>
        <label>To Date
          <input type="date" id="histTo">
        </label>
        <button class="btn" type="button" id="histFilterBtn">Filter History</button>
      </div>
      <div id="histSummaryBox"></div>
      <div class="panel flush">
        <h2 class="pad">Complete Attendance History</h2>
        <div class="table-scroll">
          <table class="list" id="histTable">
            <thead><tr><th>Attendance Date</th><th>Class</th><th>Section</th><th>Subject</th><th>Status</th><th>Verification Method</th><th>Remarks</th></tr></thead>
            <tbody></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- My Results -->
    <section class="tab" id="tab-results" hidden>
      <section class="panel printable" id="sheetPanel">
        <div class="panel-top">
          <h2>Term Marksheet</h2>
          <button class="btn small light no-print" onclick="window.print()">Print</button>
        </div>
        <div class="print-only print-title">Terasree Kali Narayan Institution, Manikganj<br><small>${esc(s.name)} &middot; Roll ${esc(s.roll)}</small></div>
        <div id="sheet"></div>
      </section>

      ${history}

      <section class="panel flush no-print" style="margin-top:20px;">
        <h2 class="pad">Subject Examination Marks (Class Tests, Quizzes, Assignments, Midterm &amp; Final)</h2>
        ${renderExamMarksSection(examMarks)}
      </section>
    </section>

    <!-- Profile -->
    <section class="tab" id="tab-profile" hidden>
      <section class="panel">
        <h2>My Details</h2>
        <table class="facts">
          <tr><th>Full Name</th><td>${esc(s.name)}</td></tr>
          <tr><th>Roll Number</th><td class="mono"><b>${esc(s.roll)}</b></td></tr>
          <tr><th>Class &amp; Section</th><td>${esc(s.class_name || ("Class " + s.class))} &middot; ${esc(s.section_name || ("Section " + two(s.section)))} &middot; Roll ${two(s.class_roll)}</td></tr>
          <tr><th>Academic Session</th><td>${esc(s.session_name) || "-"}</td></tr>
          <tr><th>Father's name</th><td>${esc(s.father_name) || "-"}</td></tr>
          <tr><th>Mother's name</th><td>${esc(s.mother_name) || "-"}</td></tr>
          <tr><th>Date of birth</th><td>${s.date_of_birth ? niceDate(s.date_of_birth) + ` (${age} years)` : "-"}</td></tr>
          <tr><th>Blood group</th><td><b class="blood">${esc(s.blood_group) || "-"}</b></td></tr>
          <tr><th>Religion</th><td>${esc(s.religion) || "-"}</td></tr>
          <tr><th>Gender</th><td>${esc(s.gender)}</td></tr>
          <tr><th>Guardian's mobile</th><td>${esc(s.phone) || "-"}</td></tr>
          <tr><th>Address</th><td>${esc(s.address) || "-"}</td></tr>
        </table>
        <p class="tiny">If anything is wrong, please tell your class teacher or the school office.</p>
      </section>
    </section>

    <!-- Change Password -->
    <section class="tab" id="tab-password" hidden>
      <section class="panel no-print" id="pw">
        <h2>Change password</h2>
        <form class="form pw-form" id="pwForm">
          <label>Current password<input type="password" id="pwOld" autocomplete="current-password" required></label>
          <label>New password<input type="password" id="pwNew" minlength="6" autocomplete="new-password" required></label>
          <label>New password again<input type="password" id="pwNew2" minlength="6" autocomplete="new-password" required></label>
          <div><button class="btn" type="submit">Save</button></div>
        </form>
        <p class="msg" id="pwMsg" role="status"></p>
      </section>
    </section>`;

  const drawMain = (i) => {
    $("#sheet").innerHTML = marksheet(results, i);
    wireExamLinks($("#sheet"), drawMain);
  };
  const drawDash = (i) => {
    $("#dashSheet").innerHTML = marksheet(results, i);
    wireExamLinks($("#dashSheet"), drawDash);
  };
  drawMain(0);
  drawDash(0);
  renderFaceStatusCard();

  $$("[data-jump]", $("#me")).forEach((a) => a.addEventListener("click", (e) => {
    e.preventDefault();
    openTab(a.dataset.jump);
  }));

  $("#refreshMyAtt").addEventListener("click", () => loadStudentAttendance("attSummaryBox", "attRecentTable"));
  $("#histFilterBtn").addEventListener("click", () => loadStudentAttendance("histSummaryBox", "histTable", true));

  // Face registration handlers
  $("#faceStatusRefreshBtn").addEventListener("click", refreshFaceStatusUI);

  $("#faceRegStartCam").addEventListener("click", async () => {
    const msg = $("#faceRegMsg");
    try {
      say(msg, "Requesting camera permission...", true);
      regStream = await window.FaceBiometrics.startCamera($("#faceRegVideo"));
      $("#faceRegCaptureBtn").disabled = false;
      $("#faceRegStopCam").hidden = false;
      say(msg, "Camera active. Center your face and click '" + ($("#faceRegCaptureBtn").textContent) + "'.", true);
    } catch (err) {
      say(msg, err.message, false);
    }
  });

  $("#faceRegStopCam").addEventListener("click", () => {
    window.FaceBiometrics.stopCamera(regStream, $("#faceRegVideo"));
    regStream = null;
    $("#faceRegCaptureBtn").disabled = true;
    $("#faceRegStopCam").hidden = true;
  });

  $("#faceRegisterForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const msg = $("#faceRegMsg");
    if (!$("#faceConsentChk").checked) {
      return say(msg, "Please accept the biometric privacy consent checkbox first.", false);
    }
    if (!regStream) {
      return say(msg, "Please click 'Start Camera Preview' first.", false);
    }

    const isUpdate = !!(faceStatus && faceStatus.registered);
    $("#faceRegCaptureBtn").disabled = true;
    try {
      const { embedding } = await window.FaceBiometrics.captureEmbedding(
        $("#faceRegVideo"),
        $("#faceRegCanvas"),
        (txt) => say(msg, txt, true)
      );
      say(msg, "Encrypting and storing biometric embedding...", true);
      const res = await api(isUpdate ? "/student/face" : "/student/face/register", {
        method: isUpdate ? "PUT" : "POST",
        body: {
          embedding,
          consent_accepted: true,
          update: isUpdate,
        },
      });
      faceStatus = res.status;
      window.FaceBiometrics.stopCamera(regStream, $("#faceRegVideo"));
      regStream = null;
      $("#faceRegStopCam").hidden = true;
      say(msg, res.message || "Face Registration Successful!", true);
      flash(res.message || "Face Registration Successful!");
      refreshFaceStatusUI();
      renderFaceStatusCard();
    } catch (err) {
      say(msg, err.message, false);
    } finally {
      $("#faceRegCaptureBtn").disabled = !regStream;
    }
  });

  $("#faceDeleteNowBtn").addEventListener("click", async () => {
    if (!confirm("Permanently delete your registered face data? You can re-register anytime later or use manual attendance.")) return;
    try {
      const res = await api("/student/face", { method: "DELETE" });
      faceStatus = res.status;
      say($("#facePrivacyMsg"), res.message, true);
      flash(res.message);
      refreshFaceStatusUI();
      renderFaceStatusCard();
    } catch (err) {
      say($("#facePrivacyMsg"), err.message, false);
    }
  });

  $("#faceWithdrawBtn").addEventListener("click", async () => {
    if (!confirm("Withdraw biometric consent and deactivate your face template?")) return;
    try {
      const res = await api("/student/face/withdraw-consent", { method: "POST" });
      faceStatus = res.status;
      say($("#facePrivacyMsg"), res.message, true);
      refreshFaceStatusUI();
      renderFaceStatusCard();
    } catch (err) {
      say($("#facePrivacyMsg"), err.message, false);
    }
  });

  $("#faceDeleteReqBtn").addEventListener("click", async () => {
    if (!confirm("Request permanent deletion of your biometric data? Your active template will be wiped immediately.")) return;
    try {
      const res = await api("/student/face/deletion-request", {
        method: "POST",
        body: { reason: $("#faceDeleteReason").value.trim() },
      });
      faceStatus = res.status;
      $("#faceDeleteReason").value = "";
      say($("#facePrivacyMsg"), res.message, true);
      refreshFaceStatusUI();
      renderFaceStatusCard();
    } catch (err) {
      say($("#facePrivacyMsg"), err.message, false);
    }
  });

  // Give Attendance handlers
  $("#dashRefreshCoursesBtn").addEventListener("click", refreshStudentCourses);
  $("#dashCourseList").addEventListener("click", handleStudentCourseAction);
  $("#giveAttCourseList").addEventListener("click", handleStudentCourseAction);
  $("#checkSessionBtn").addEventListener("click", loadActiveAttendanceSession);
  $("#stopAttCamBtn").addEventListener("click", () => {
    window.FaceBiometrics.stopCamera(attStream, $("#faceAttVideo"));
    attStream = null;
    $("#stopAttCamBtn").hidden = true;
  });

  $("#pwForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    if ($("#pwNew").value !== $("#pwNew2").value) {
      say($("#pwMsg"), "The new passwords don't match.", false);
      return;
    }
    try {
      await api("/student/password", { method: "POST", body: { current: $("#pwOld").value, new: $("#pwNew").value } });
      e.target.reset();
      say($("#pwMsg"), "Password changed.", true);
      const w = $(".warn");
      if (w) w.remove();
    } catch (err) {
      say($("#pwMsg"), err.message, false);
    }
  });
}

async function refreshStudentCourses() {
  try {
    const res = await api("/student/courses");
    studentCoursesList = (res && res.courses) || [];
    if (res && typeof res.face_registered === "boolean" && faceStatus) {
      faceStatus.registered = res.face_registered;
      faceStatus.biometric_enabled = res.biometric_enabled;
    }
    renderCourseBars("#dashCourseList", studentCoursesList);
    renderCourseBars("#giveAttCourseList", studentCoursesList);
    renderDashActiveSessionFromCourses(res);
  } catch (_) {}
}

function renderDashActiveSessionFromCourses(res) {
  const box = $("#dashActiveSessionBanner");
  if (!box) return;
  const activeCourses = studentCoursesList.filter((c) => c.active && c.session && !c.already_submitted);
  if (activeCourses.length) {
    box.innerHTML = `<div class="info-box"><b>${activeCourses.length} Course Face Attendance Session(s) Active</b> &mdash; Select the active course above and click <b>Give Face Attendance</b>.</div>`;
  } else {
    box.innerHTML = "";
  }
}

function renderCourseBars(containerSelector, courses) {
  const box = $(containerSelector);
  if (!box) return;
  if (!courses || !courses.length) {
    box.innerHTML = `<p class="muted">No courses assigned yet.</p>`;
    stopStuCountdown();
    return;
  }

  let minActiveRem = 0;
  box.innerHTML = courses.map((c) => {
    const isAct = c.active && c.session;
    const isPaused = c.face_attendance_status === "PAUSED";
    const isExp = c.expired && c.session;
    const isClosed = c.closed && c.session;
    const rem = Number(c.remaining_seconds || 0);
    if (isAct && rem > 0 && (minActiveRem === 0 || rem < minActiveRem)) {
      minActiveRem = rem;
    }

    const barCls = isAct ? "is-active" : isExp ? "is-expired" : "";
    const statusLabel = isAct
      ? `<span class="pill active">Status: FACE ATTENDANCE ACTIVE</span>`
      : isPaused
        ? `<span class="pill paused">Status: PAUSED</span>`
        : isExp
          ? `<span class="pill expired">Status: EXPIRED</span>`
          : isClosed
            ? `<span class="pill stopped">Status: Attendance Closed</span>`
            : `<span class="pill stopped">Status: Attendance Not Active</span>`;

    let subBadge = "";
    if (c.already_submitted && c.student_attendance_status) {
      const mText = c.verification_method === "FACE" ? "FACE" : (c.verification_method || "RECORDED");
      subBadge = `<span class="pill present">Your Attendance: ${esc(c.student_attendance_status)} (${esc(mText)})</span>`;
    } else if (isExp && c.student_attendance_status) {
      subBadge = `<span class="pill ${esc(c.student_attendance_status.toLowerCase())}">Your Attendance: ${esc(c.student_attendance_status)}</span>`;
    }

    const sum = c.summary || {};
    const sumText = sum.total_classes
      ? `Attendance: ${sum.total_present}/${sum.total_classes} (${(sum.attendance_percentage || 0).toFixed(0)}%)`
      : "No records yet";

    let timeMeta = "";
    if (c.session && (isAct || isPaused || isExp)) {
      const stClock = fmtLocalClock(c.session.start_time_iso, c.session.start_time);
      const exClock = fmtLocalClock(c.session.expires_at_iso, c.session.expires_at);
      timeMeta = `<div class="course-bar-sub" style="margin-top:4px;margin-bottom:0;">Attendance Started: <b>${esc(stClock)}</b> &middot; Attendance Expires: <b>${esc(exClock)}</b></div>`;
    }

    let actionBtn = "";
    if (isAct && !c.already_submitted && c.session) {
      actionBtn = `<button type="button" class="btn small" data-give-course-ses="${c.session.id}" data-give-course-sub="${c.subject_id}">Give Face Attendance</button>`;
    } else if (c.already_submitted) {
      actionBtn = `<button type="button" class="btn small light" disabled>Attendance Submitted</button>`;
    } else if (isExp) {
      actionBtn = `<button type="button" class="btn small light" disabled>Face Attendance Expired</button>`;
    } else if (isClosed) {
      actionBtn = `<button type="button" class="btn small light" disabled>Face Attendance Closed</button>`;
    } else {
      actionBtn = `<button type="button" class="btn small light" disabled>Face Attendance Not Available</button>`;
    }

    return `
      <div class="course-bar ${barCls}">
        <div class="course-bar-info">
          <div class="course-bar-title">Course: ${esc(c.subject_name)}${c.subject_code ? ` <small class="mono muted">(${esc(c.subject_code)})</small>` : ""}</div>
          <div class="course-bar-sub">Teacher: <b>${esc(c.teacher_name || "Not Assigned")}</b> &middot; ${esc(c.class_name)} &middot; ${esc(c.section_name)} &middot; ${sumText}</div>
          <div class="course-bar-status">
            ${statusLabel}
            ${isAct ? `<span class="pill active mono" data-stu-cd-id="${c.session.id}" data-stu-cd-sec="${rem}">Time Remaining: ${fmtRemTime(rem)}</span>` : ""}
            ${subBadge}
          </div>
          ${timeMeta}
        </div>
        <div class="course-bar-act">${actionBtn}</div>
      </div>`;
  }).join("");

  if (courses.some((c) => c.active && c.remaining_seconds > 0)) {
    startStuCourseCountdowns(() => {
      refreshStudentCourses();
      refreshDashboardAttendance();
    });
  } else {
    stopStuCountdown();
  }
}

function startStuCourseCountdowns(onExpire) {
  stopStuCountdown();
  stuCountdownTimer = setInterval(() => {
    let expiredAny = false;
    $$("[data-stu-cd-sec]").forEach((el) => {
      let sec = Math.max(0, Number(el.dataset.stuCdSec || 0) - 1);
      el.dataset.stuCdSec = String(sec);
      el.textContent = `Time Remaining: ${fmtRemTime(sec)}`;
      if (sec <= 0) expiredAny = true;
    });
    if (expiredAny) {
      stopStuCountdown();
      if (onExpire) onExpire();
    }
  }, 1000);
}

async function handleStudentCourseAction(e) {
  const btn = e.target.closest("[data-give-course-ses]");
  if (!btn) return;
  const sesId = +btn.dataset.giveCourseSes;
  const subId = Number(btn.dataset.giveCourseSub || 0);
  location.href = `/student/face-attendance?session_id=${sesId}${subId ? `&course_id=${subId}` : ""}`;
}

async function refreshFaceStatusUI() {
  try {
    faceStatus = await api("/student/face/status");
  } catch (err) {
    if (err.status === 401) location.replace("login.html");
    return;
  }
  const fs = faceStatus;
  const capBtn = $("#faceRegCaptureBtn");
  if (capBtn) {
    capBtn.textContent = fs.registered ? "2. Detect & Update My Face" : "2. Detect & Register My Face";
  }
  const delNowBtn = $("#faceDeleteNowBtn");
  if (delNowBtn) {
    delNowBtn.hidden = !fs.registered;
  }
  $("#faceStatusSummary").innerHTML = `
    <table class="facts">
      <tr><th>Face Registration Status</th><td>${fs.registered ? `<span class="pill active">Registered</span>` : `<span class="pill stopped">Not Registered</span>`}</td></tr>
      <tr><th>Consent Status</th><td>${consentBadge(fs.consent_status)}</td></tr>
      <tr><th>Registration Date</th><td>${fs.registration_date ? esc(fs.registration_date) : "-"}</td></tr>
      <tr><th>Template Retention Until</th><td>${fs.retention_expires_at ? esc(fs.retention_expires_at) : "-"}</td></tr>
      <tr><th>Biometric System Status</th><td>${fs.biometric_enabled ? `<span class="pill active">Enabled</span>` : `<span class="pill inactive">Disabled by Admin</span>`}</td></tr>
      ${fs.pending_deletion_request ? `<tr><th>Deletion Request</th><td><span class="pill pending">Pending Admin Review (Template Wiped)</span></td></tr>` : ""}
    </table>`;
}

let activeAttSession = null;

async function startCourseFaceInterface(sessionId) {
  const banner = $("#activeSessionBanner");
  const scanArea = $("#faceScanArea");
  const msg = $("#faceAttMsg");
  if (!banner) return;

  const course = studentCoursesList.find((c) => c.session && c.session.id === sessionId);
  if (!course || !course.active || !course.session) {
    scanArea.hidden = true;
    banner.innerHTML = `<div class="warn">Selected course face attendance session is no longer active.</div>`;
    return;
  }
  if (course.already_submitted) {
    scanArea.hidden = true;
    banner.innerHTML = `<div class="info-box"><b>Your Attendance: ${esc(course.student_attendance_status || "PRESENT")}</b> for <b>${esc(course.subject_name)}</b>.</div>`;
    return;
  }
  if (faceStatus && !faceStatus.biometric_enabled) {
    scanArea.hidden = true;
    banner.innerHTML = `<div class="warn">Biometric face attendance is currently disabled by Admin. Please ask your teacher for manual attendance.</div>`;
    return;
  }
  if (faceStatus && !faceStatus.registered) {
    scanArea.hidden = true;
    banner.innerHTML = `<div class="warn">You have not registered your face yet. <a href="#face-register" id="goRegLink">Register My Face</a> (optional) or ask your teacher for Manual Verification.</div>`;
    const lnk = $("#goRegLink");
    if (lnk) lnk.onclick = (e) => { e.preventDefault(); openTab("face-register"); };
    return;
  }

  const ses = course.session;
  activeAttSession = ses;
  banner.innerHTML = `
    <div class="info-box" style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">
      <div>
        <b>SELECTED COURSE: ${esc(course.subject_name)}</b> &middot; <span class="pill active">ACTIVE</span><br>
        Teacher: <b>${esc(course.teacher_name || ses.teacher_name)}</b> &middot; ${esc(ses.class_name)} &middot; ${esc(ses.section_name)} &middot; Date: ${niceDate(ses.attendance_date)}
      </div>
      <span class="pill active mono" data-stu-cd-sec="${ses.remaining_seconds || 0}">Remaining Time: ${fmtRemTime(ses.remaining_seconds || 0)}</span>
    </div>`;

  scanArea.hidden = false;
  msg.textContent = "";
  $("#scanFaceBtn").onclick = () => performFaceAttendanceScan(ses.id, course.subject_id);

  // Open camera permission interface automatically when Give Face Attendance is clicked
  if (!attStream && window.FaceBiometrics) {
    try {
      say(msg, "Requesting camera permission...", true);
      attStream = await window.FaceBiometrics.startCamera($("#faceAttVideo"));
      $("#stopAttCamBtn").hidden = false;
      say(msg, "Camera ready. Click 'SCAN MY FACE' to verify and submit attendance for " + course.subject_name + ".", true);
    } catch (err) {
      say(msg, err.message, false);
    }
  }
}

async function loadActiveAttendanceSession() {
  const banner = $("#activeSessionBanner");
  const scanArea = $("#faceScanArea");
  if (!banner) return;

  try {
    const res = await api("/student/courses");
    studentCoursesList = (res && res.courses) || [];
    if (faceStatus) {
      faceStatus.registered = res.face_registered;
      faceStatus.biometric_enabled = res.biometric_enabled;
    } else {
      faceStatus = { registered: res.face_registered, biometric_enabled: res.biometric_enabled };
    }
    renderCourseBars("#giveAttCourseList", studentCoursesList);

    if (!res.biometric_enabled) {
      banner.innerHTML = `<div class="warn">Biometric face attendance is currently disabled by Admin. Please ask your teacher for manual attendance.</div>`;
      scanArea.hidden = true;
      return;
    }

    if (selectedCourseSessionId) {
      const stillValid = studentCoursesList.find((c) => c.session && c.session.id === selectedCourseSessionId && c.active && !c.already_submitted);
      if (stillValid) {
        await startCourseFaceInterface(selectedCourseSessionId);
        return;
      }
      selectedCourseSessionId = null;
    }

    const firstActive = studentCoursesList.find((c) => c.active && c.session && !c.already_submitted);
    if (firstActive) {
      banner.innerHTML = `<div class="info-box">Click <b>Give Face Attendance</b> on an active course above to open camera verification for that specific course.</div>`;
    } else {
      banner.innerHTML = `<div class="info-box"><b>No active face attendance session right now.</b> When a course teacher activates face attendance, its <b>Give Face Attendance</b> button will become clickable above.</div>`;
    }
    scanArea.hidden = true;
  } catch (err) {
    if (err.status === 401) location.replace("login.html");
    else banner.innerHTML = `<div class="warn">${esc(err.message)}</div>`;
  }
}

async function performFaceAttendanceScan(sessionId, subjectId) {
  const msg = $("#faceAttMsg");
  const btn = $("#scanFaceBtn");
  btn.disabled = true;
  try {
    if (!attStream) {
      say(msg, "Requesting camera permission...", true);
      attStream = await window.FaceBiometrics.startCamera($("#faceAttVideo"));
      $("#stopAttCamBtn").hidden = false;
    }
    const { embedding, liveness_frames } = await window.FaceBiometrics.captureEmbedding(
      $("#faceAttVideo"),
      $("#faceAttCanvas"),
      (txt) => say(msg, txt, true)
    );
    say(msg, "Verifying your face against your registered template...", true);
    const res = await api("/student/attendance/face-verify", {
      method: "POST",
      body: {
        attendance_session_id: sessionId,
        subject_id: subjectId || 0,
        embedding,
        liveness_frames,
      },
    });
    window.FaceBiometrics.stopCamera(attStream, $("#faceAttVideo"));
    attStream = null;
    $("#stopAttCamBtn").hidden = true;
    selectedCourseSessionId = null;
    say(msg, res.message || "Attendance Submitted Successfully!", true);
    flash(res.message || "Attendance Submitted Successfully!");
    await Promise.all([
      refreshStudentCourses(),
      loadActiveAttendanceSession(),
      loadStudentAttendance("attSummaryBox", "attRecentTable"),
      refreshDashboardAttendance(),
    ]);
  } catch (err) {
    let text = err.message;
    if (err.data && typeof err.data.attempts_remaining === "number") {
      text += ` (Attempts remaining: ${err.data.attempts_remaining})`;
    }
    say(msg, text, false);
  } finally {
    btn.disabled = false;
  }
}

async function refreshDashboardAttendance() {
  if (!$("#dashAttSummary")) return;
  const q = new URLSearchParams();
  if (stuData && stuData.student && stuData.student.academic_session_id) {
    q.set("session_id", stuData.student.academic_session_id);
  }
  try {
    const d = await api("/student/attendance?" + q);
    if (stuData) {
      stuData.attendance_summary = d.summary;
      stuData.recent_attendance = d.records;
    }
    const sumBox = $("#dashAttSummary");
    const tbody = $("#dashRecentAttBody");
    if (sumBox) sumBox.innerHTML = renderSummaryCards(d.summary);
    if (tbody) tbody.innerHTML = renderAttendanceRows((d.records || []).slice(0, 6));
  } catch (_) { /* ignore background refresh errors */ }
}

async function loadStudentAttendance(summaryBoxId, tableId, useHistoryFilters = false) {
  const q = new URLSearchParams();
  if (useHistoryFilters) {
    if ($("#histSession").value) q.set("session_id", $("#histSession").value);
    if ($("#histFrom").value) q.set("from", $("#histFrom").value);
    if ($("#histTo").value) q.set("to", $("#histTo").value);
  } else if (stuData && stuData.student && stuData.student.academic_session_id) {
    q.set("session_id", stuData.student.academic_session_id);
  }
  try {
    const d = await api("/student/attendance?" + q);
    const box = $("#" + summaryBoxId);
    const tbody = $(`#${tableId} tbody`);
    if (box) box.innerHTML = renderSummaryCards(d.summary);
    if (tbody) tbody.innerHTML = renderAttendanceRows(d.records);
  } catch (err) {
    if (err.status === 401) location.replace("login.html");
    else flash(err.message, false);
  }
}
