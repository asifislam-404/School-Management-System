// student corner: own details, marks and password

$("#logout").addEventListener("click", async () => {
  await api("/student/logout", { method: "POST" }).catch(() => {});
  location.href = "login.html";
});

api("/student/me").then(show).catch(() => location.replace("login.html"));

function show({ student: s, results, default_password }) {
  const age = s.date_of_birth ? Math.floor((Date.now() - new Date(s.date_of_birth)) / 31557600000) : null;
  const last = results[0];

  const history = results.length > 1 ? `
    <section class="panel no-print">
      <h2>GPA in each exam</h2>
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

  $("#me").innerHTML = `
    ${default_password ? `<p class="warn no-print">You are still using your roll number as password. Anyone who knows your roll can see your marks &ndash; <a href="#pw">change it now</a>.</p>` : ""}

    <section class="panel idcard">
      <div class="id-pic" aria-hidden="true">${esc(initials(s.name))}</div>
      <div class="id-main">
        <h1>${esc(s.name)}</h1>
        <p>Class ${s.class} &middot; Section ${two(s.section)} &middot; Roll ${two(s.class_roll)}</p>
        <p class="rollno">Roll no. <b>${esc(s.roll)}</b></p>
      </div>
      ${last ? `
      <div class="id-last">
        <small>Last exam (${esc(last.exam)})</small>
        <b>GPA ${last.gpa.toFixed(2)}</b>
        <span>${last.position ? nth(last.position) + " in class" : ""}</span>
      </div>` : ""}
    </section>

    <div class="pgrid">
      <section class="panel">
        <h2>My details</h2>
        <table class="facts">
          <tr><th>Father's name</th><td>${esc(s.father_name) || "-"}</td></tr>
          <tr><th>Mother's name</th><td>${esc(s.mother_name) || "-"}</td></tr>
          <tr><th>Date of birth</th><td>${s.date_of_birth ? niceDate(s.date_of_birth) + ` (${age} years)` : "-"}</td></tr>
          <tr><th>Blood group</th><td><b class="blood">${esc(s.blood_group) || "-"}</b></td></tr>
          <tr><th>Religion</th><td>${esc(s.religion) || "-"}</td></tr>
          <tr><th>Gender</th><td>${esc(s.gender)}</td></tr>
          <tr><th>Guardian's mobile</th><td>${esc(s.phone) || "-"}</td></tr>
          <tr><th>Address</th><td>${esc(s.address) || "-"}</td></tr>
        </table>
        <p class="tiny">If anything is wrong, please tell your class teacher.</p>
      </section>

      <section class="panel printable" id="sheetPanel">
        <div class="panel-top">
          <h2>Marksheet</h2>
          <button class="btn small light no-print" onclick="window.print()">Print</button>
        </div>
        <div class="print-only print-title">Terasree Kali Narayan Institution, Manikganj<br><small>${esc(s.name)} &middot; Roll ${esc(s.roll)}</small></div>
        <div id="sheet"></div>
      </section>
    </div>

    ${history}

    <section class="panel no-print" id="pw">
      <h2>Change password</h2>
      <form class="form pw-form" id="pwForm">
        <label>Current password<input type="password" id="pwOld" autocomplete="current-password" required></label>
        <label>New password<input type="password" id="pwNew" minlength="6" autocomplete="new-password" required></label>
        <label>New password again<input type="password" id="pwNew2" minlength="6" autocomplete="new-password" required></label>
        <div><button class="btn" type="submit">Save</button></div>
      </form>
      <p class="msg" id="pwMsg" role="status"></p>
    </section>`;

  document.title = `${s.name} | Terasree Kali Narayan Institution`;

  const draw = (i) => {
    $("#sheet").innerHTML = marksheet(results, i);
    wireExamLinks($("#sheet"), draw);
  };
  draw(0);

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
