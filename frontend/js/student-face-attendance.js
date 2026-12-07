// Dedicated /student/face-attendance page: real-time session sync, countdown, camera capture & verification

let faStream = null;
let faSessionId = null;
let faDetail = null;
let faRemainingSec = 0;
let faCdTimer = null;
let faPollTimer = null;
let faBusy = false;

function stopFaCamera() {
  if (window.FaceBiometrics) {
    window.FaceBiometrics.stopCamera(faStream, $("#faVideo"));
  }
  faStream = null;
  const stopBtn = $("#stopCamBtn");
  if (stopBtn) stopBtn.hidden = true;
}

function stopFaTimers() {
  if (faCdTimer) {
    clearInterval(faCdTimer);
    faCdTimer = null;
  }
  if (faPollTimer) {
    clearInterval(faPollTimer);
    faPollTimer = null;
  }
}

function fmtMMSS(sec) {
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

function getQuerySessionId() {
  const sp = new URLSearchParams(location.search);
  const sid = Number(sp.get("session_id") || 0);
  return sid > 0 ? sid : 0;
}

$("#logoutBtn").addEventListener("click", async () => {
  stopFaTimers();
  stopFaCamera();
  await api("/student/logout", { method: "POST" }).catch(() => {});
  location.href = "/login.html";
});

$("#stopCamBtn").addEventListener("click", () => {
  stopFaCamera();
});

async function initFaceAttendancePage() {
  faSessionId = getQuerySessionId();
  if (!faSessionId) {
    // Fallback: pick first active enrolled course session if student navigated directly to /student/face-attendance
    try {
      const coursesRes = await api("/student/courses");
      const active = (coursesRes.courses || []).find((c) => c.active && c.session && !c.already_submitted);
      if (active && active.session) {
        faSessionId = active.session.id;
        history.replaceState(null, "", `/student/face-attendance?session_id=${faSessionId}&course_id=${active.subject_id}`);
      } else {
        $("#faLoadingBox").hidden = true;
        $("#faErrorBox").hidden = false;
        $("#faErrorBox").innerHTML = `
          <h2>No Active Course Selected</h2>
          <p class="muted">There is currently no active face attendance session selected. Go back to your Student Dashboard and click <b>Give Face Attendance</b> on an active course.</p>
          <a class="btn small" href="/student.html">Go to Student Dashboard</a>`;
        return;
      }
    } catch (err) {
      if (err.status === 401) return location.replace("/login.html");
      $("#faLoadingBox").hidden = true;
      $("#faErrorBox").hidden = false;
      $("#faErrorBox").innerHTML = `<div class="warn">${esc(err.message)}</div><a class="btn small" href="/student.html">Back to Dashboard</a>`;
      return;
    }
  }

  await loadSessionDetail(false);
  startFaPolling();
}

function startFaPolling() {
  stopFaTimers();
  faCdTimer = setInterval(() => {
    if (!faDetail || !faDetail.active) return;
    if (faRemainingSec > 0) {
      faRemainingSec--;
      updateCountdownBadge();
    }
    if (faRemainingSec <= 0) {
      loadSessionDetail(true);
    }
  }, 1000);

  faPollTimer = setInterval(() => {
    loadSessionDetail(true);
  }, 3000);
}

function updateCountdownBadge() {
  const badge = $("#faCountdownBadge");
  if (!badge || !faDetail) return;
  const ses = faDetail.session;
  if (faDetail.active) {
    badge.className = "pill active mono";
    badge.textContent = `Time Remaining: ${fmtMMSS(faRemainingSec)}`;
  } else if (ses.status === "EXPIRED" || faDetail.expired) {
    badge.className = "pill expired mono";
    badge.textContent = "EXPIRED (00:00)";
  } else if (ses.status === "STOPPED" || faDetail.closed) {
    badge.className = "pill stopped mono";
    badge.textContent = "CLOSED";
  } else if (ses.status === "PAUSED" || faDetail.paused) {
    badge.className = "pill paused mono";
    badge.textContent = `PAUSED (${fmtMMSS(faRemainingSec)})`;
  } else {
    badge.className = "pill stopped mono";
    badge.textContent = esc(ses.status);
  }
}

async function loadSessionDetail(silent) {
  if (!faSessionId) return;
  try {
    const d = await api(`/student/attendance/sessions/${faSessionId}`);
    faDetail = d;
    faRemainingSec = Number((d.session && d.session.remaining_seconds) || 0);
    $("#faLoadingBox").hidden = true;
    $("#faErrorBox").hidden = true;
    $("#faSessionCard").hidden = false;
    renderSessionDetail();
  } catch (err) {
    if (err.status === 401) return location.replace("/login.html");
    if (!silent) {
      $("#faLoadingBox").hidden = true;
      $("#faSessionCard").hidden = true;
      $("#faErrorBox").hidden = false;
      $("#faErrorBox").innerHTML = `
        <h2>Unable to Open Face Attendance</h2>
        <div class="warn">${esc(err.message)}</div>
        <a class="btn small" href="/student.html">Back to Student Dashboard</a>`;
    }
  }
}

function renderSessionDetail() {
  if (!faDetail || !faDetail.session) return;
  const stu = faDetail.student || {};
  const ses = faDetail.session;

  $("#faCourseHeading").textContent = `${ses.subject_name}${ses.subject_code ? ` (${ses.subject_code})` : ""}`;
  $("#faSessionSubheading").textContent = `${ses.class_name} · ${ses.section_name} · ${niceDate(ses.attendance_date)}`;

  const statusPill = faDetail.active
    ? `<span class="pill active">ACTIVE</span>`
    : faDetail.expired
      ? `<span class="pill expired">EXPIRED</span>`
      : faDetail.closed
        ? `<span class="pill stopped">CLOSED</span>`
        : faDetail.paused
          ? `<span class="pill paused">PAUSED</span>`
          : `<span class="pill stopped">${esc(ses.status)}</span>`;
  $("#faStatusBadge").innerHTML = statusPill;
  updateCountdownBadge();

  $("#faDetailsTable").innerHTML = `
    <tr><th>Student Name</th><td><b>${esc(stu.name)}</b></td></tr>
    <tr><th>Registration / Roll No.</th><td class="mono"><b>${esc(stu.roll)}</b></td></tr>
    <tr><th>Course Name</th><td><b>${esc(ses.subject_name)}</b>${ses.subject_code ? ` <span class="mono muted">(${esc(ses.subject_code)})</span>` : ""}</td></tr>
    <tr><th>Teacher Name</th><td><b>${esc(ses.teacher_name)}</b></td></tr>
    <tr><th>Attendance Session ID</th><td class="mono">#${ses.id} (${esc(ses.session_code)})</td></tr>
    <tr><th>Attendance Started</th><td>${esc(fmtLocalClock(ses.start_time_iso, ses.start_time))}</td></tr>
    <tr><th>Attendance Expires</th><td>${esc(fmtLocalClock(ses.expires_at_iso, ses.expires_at))}</td></tr>
    <tr><th>Remaining Time</th><td class="mono"><b>${faDetail.active ? fmtMMSS(faRemainingSec) : "00:00 (" + esc(ses.status) + ")"}</b></td></tr>`;

  const alertBox = $("#faStatusAlert");
  const successBox = $("#faSuccessBox");
  const camArea = $("#faCameraArea");
  const startBtn = $("#startFaceRecBtn");

  if (faDetail.already_submitted) {
    stopFaCamera();
    camArea.hidden = true;
    alertBox.innerHTML = "";
    successBox.hidden = false;
    $("#faSuccessCourse").textContent = ses.subject_name;
    $("#faSuccessTeacher").textContent = ses.teacher_name;
    $("#faSuccessSession").textContent = `#${ses.id} (${ses.session_code})`;
    return;
  }

  successBox.hidden = true;

  if (!faDetail.biometric_enabled) {
    stopFaCamera();
    camArea.hidden = true;
    alertBox.innerHTML = `<div class="warn">Biometric face attendance is disabled by Admin. Please ask your teacher for manual attendance.</div>`;
    return;
  }

  if (!faDetail.active) {
    stopFaCamera();
    camArea.hidden = false;
    startBtn.disabled = true;
    if (faDetail.expired) {
      alertBox.innerHTML = `<div class="warn"><b>Attendance Time Expired.</b> New submissions are rejected for this session. Status: <b>${esc(faDetail.student_attendance_status || "ABSENT")}</b>.</div>`;
    } else if (faDetail.closed) {
      alertBox.innerHTML = `<div class="warn"><b>Attendance Session Closed by Teacher.</b> Face attendance is no longer available for this session.</div>`;
    } else if (faDetail.paused) {
      alertBox.innerHTML = `<div class="warn"><b>Attendance Session Paused by Teacher.</b> Please wait until your teacher resumes it.</div>`;
    } else {
      alertBox.innerHTML = `<div class="warn">This attendance session is no longer active.</div>`;
    }
    return;
  }

  if (!faDetail.face_registered) {
    stopFaCamera();
    camArea.hidden = true;
    alertBox.innerHTML = `<div class="warn">Your face is not registered yet. Please <a href="/student.html#face-register">Register My Face</a> first or ask your teacher for manual attendance.</div>`;
    return;
  }

  alertBox.innerHTML = `<div class="info-box">Session is active. Click <b>Start Face Recognition</b> to open your camera, verify your face, and mark <b>PRESENT</b> for <b>${esc(ses.subject_name)}</b>.</div>`;
  camArea.hidden = false;
  if (!faBusy) startBtn.disabled = false;
}

$("#startFaceRecBtn").addEventListener("click", async () => {
  if (!faDetail || !faDetail.active || faBusy) return;
  const msg = $("#faVerifyMsg");
  const btn = $("#startFaceRecBtn");
  faBusy = true;
  btn.disabled = true;
  try {
    if (!faStream) {
      say(msg, "Requesting camera permission...", true);
      faStream = await window.FaceBiometrics.startCamera($("#faVideo"));
      $("#stopCamBtn").hidden = false;
      // Short pause so user sees live camera preview clearly before frame capture
      await new Promise((r) => setTimeout(r, 450));
    }
    const { embedding, liveness_frames } = await window.FaceBiometrics.captureEmbedding(
      $("#faVideo"),
      $("#faCanvas"),
      (txt) => say(msg, txt, true)
    );
    say(msg, "Verifying your face & course enrollment...", true);
    const res = await api("/student/attendance/face-verify", {
      method: "POST",
      body: {
        attendance_session_id: faDetail.session.id,
        subject_id: faDetail.session.subject_id,
        embedding,
        liveness_frames,
      },
    });
    stopFaCamera();
    say(msg, res.message || "ATTENDANCE SUCCESSFUL", true);
    flash("ATTENDANCE SUCCESSFUL");
    await loadSessionDetail(false);
  } catch (err) {
    let text = err.message || "Face verification failed.";
    if (err.data && typeof err.data.attempts_remaining === "number") {
      text += ` (Attempts remaining: ${err.data.attempts_remaining})`;
    }
    say(msg, text, false);
    await loadSessionDetail(true);
  } finally {
    faBusy = false;
    if (faDetail && faDetail.active && !faDetail.already_submitted) {
      btn.disabled = false;
    }
  }
});

document.addEventListener("visibilitychange", () => {
  if (!document.hidden && faSessionId) loadSessionDetail(true);
});

initFaceAttendancePage();
