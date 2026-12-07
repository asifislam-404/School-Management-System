// shared public site script across all pages

$("#year").textContent = new Date().getFullYear();
$("#today").textContent = new Date().toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric" });

// mobile menu
if ($("#menuBtn") && $("#mainNav")) {
  $("#menuBtn").addEventListener("click", () => {
    const open = $("#mainNav").classList.toggle("open");
    $("#menuBtn").setAttribute("aria-expanded", open);
  });
  $$("#mainNav a").forEach((a) => a.addEventListener("click", () => {
    $("#mainNav").classList.remove("open");
  }));
}

// grading table (academic page)
if ($("#gradeTable tbody")) {
  $("#gradeTable tbody").innerHTML = GRADE_SCALE.map(([lo, hi, g, p]) =>
    `<tr><td>${lo} &ndash; ${hi}</td><td>${gradeTag(g)}</td><td>${p}</td></tr>`).join("");
}

// numbers for "school at a glance"
if ($("#f-students")) {
  api("/overview").then((d) => {
    $("#f-students").textContent = d.students;
    if ($("#f-teachers")) $("#f-teachers").textContent = d.teachers;
    if ($("#f-pass")) $("#f-pass").textContent = d.pass_rate + "%";
  }).catch(() => {});
}

// teachers directory
if ($("#teacherList")) {
  api("/teachers").then((list) => {
    $("#teacherList").innerHTML = list.map((t) => `
      <div class="teacher">
        <div class="t-pic" aria-hidden="true">${esc(initials(t.name))}</div>
        <div>
          <b>${esc(t.name)}</b>
          <span>${esc(t.designation)}</span>
          <small>${esc(t.subject)} &middot; ${esc(t.qualification)}</small>
        </div>
      </div>`).join("");
  }).catch((e) => { $("#teacherList").innerHTML = `<p class="muted">${esc(e.message)}</p>`; });
}

// notices (ticker + sidebar on every page, full board on notices.html)
let allNotices = [];
function drawNotices() {
  if (!$("#noticeTable")) return;
  const type = $("#noticeType") ? $("#noticeType").value : "";
  const list = allNotices.filter((n) => !type || n.category === type);
  if (!list.length) {
    $("#noticeTable").innerHTML = `<p class="muted">Nothing here right now.</p>`;
    return;
  }
  $("#noticeTable").innerHTML = list.map((n) => `
    <article class="notice${n.important ? " imp" : ""}">
      <div class="n-date">${niceDate(n.posted_on)}</div>
      <div>
        <h4>${esc(n.title)} ${n.important ? `<span class="new">Important</span>` : ""}</h4>
        <p>${esc(n.body)}</p>
        <small class="muted">${esc(n.category)}</small>
      </div>
    </article>`).join("");
}
if ($("#noticeType")) $("#noticeType").addEventListener("change", drawNotices);

if ($("#noticeTable") || $("#sideNotices") || $("#ticker")) {
  api("/notices").then((list) => {
    allNotices = list;
    drawNotices();
    if ($("#sideNotices")) {
      $("#sideNotices").innerHTML = list.slice(0, 5).map((n) => `
        <li><a href="notices.html">${esc(n.title)}</a><small>${niceDate(n.posted_on)}</small></li>`).join("");
    }
    if ($("#ticker")) {
      const items = list.slice(0, 5).map((n) => `<span>${esc(n.title)}</span>`).join("<i>&#9670;</i>");
      $("#ticker").innerHTML = items + "<i>&#9670;</i>" + items; // twice, so the loop has no gap
    }
  }).catch(() => {
    const m = "Could not load notices. Is the Go server running?";
    if ($("#noticeTable")) $("#noticeTable").innerHTML = `<p class="muted">${m}</p>`;
    if ($("#sideNotices")) $("#sideNotices").innerHTML = `<li class="muted">${m}</li>`;
    if ($("#ticker")) $("#ticker").textContent = m;
  });
}

// result search (inline on result.html, modal dialog on other pages)
async function findResult(roll) {
  $("#rollMsg").textContent = "";
  if (!/^\d{6}$/.test(roll)) {
    $("#rollMsg").textContent = "Please type all 6 digits, e.g. 090103";
    return;
  }
  let d;
  try { d = await api("/results/" + roll); } catch (e) {
    $("#rollMsg").textContent = e.message;
    return;
  }
  const inline = $("#resultInline");
  if (inline) {
    const draw = (i) => {
      inline.hidden = false;
      inline.innerHTML = `
        <div class="result-head no-print">
          <div>
            <h3>${esc(d.name)}</h3>
            <p>Roll ${esc(d.roll)} &middot; Class ${d.class} &middot; Section ${two(d.section)}</p>
          </div>
          <button class="btn light small" type="button" onclick="window.print()">Print marksheet</button>
        </div>
        <div class="print-only print-title">Terasree Kali Narayan Institution, Manikganj<br><small>${esc(d.name)} &middot; Roll ${esc(d.roll)} &middot; Class ${d.class} &middot; Section ${two(d.section)}</small></div>
        ${marksheet(d.results, i)}`;
      wireExamLinks(inline, draw);
    };
    draw(0);
    return;
  }
  const draw = (i) => {
    $("#resultBox").innerHTML = `
      <div class="dlg-head">
        <div>
          <h3 id="rTitle">${esc(d.name)}</h3>
          <p>Roll ${esc(d.roll)} &middot; Class ${d.class} &middot; Section ${two(d.section)}</p>
        </div>
        <button class="x" data-close aria-label="Close">&times;</button>
      </div>
      <div class="dlg-body">
        <div class="print-only print-title">Terasree Kali Narayan Institution, Manikganj</div>
        ${marksheet(d.results, i)}
        <p class="no-print right"><button class="btn light" onclick="window.print()">Print</button></p>
      </div>`;
    wireExamLinks($("#resultBox"), draw);
  };
  draw(0);
  openDlg($("#resultDlg"));
}
if ($("#resultForm")) {
  $("#resultForm").addEventListener("submit", (e) => {
    e.preventDefault();
    findResult($("#roll").value.trim());
  });
}
$$("[data-roll]").forEach((a) => a.addEventListener("click", (e) => {
  e.preventDefault();
  if ($("#roll")) $("#roll").value = a.dataset.roll;
  findResult(a.dataset.roll);
}));
if ($("#resultInline")) {
  const qRoll = new URLSearchParams(location.search).get("roll");
  if (qRoll) {
    $("#roll").value = qRoll.trim();
    findResult(qRoll.trim());
  }
}

// forms (admission & contact)
function sendForm(form, path, body) {
  if (!form) return;
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const btn = $("button[type=submit]", form);
    const out = $(".msg", form);
    btn.disabled = true;
    try {
      const r = await api(path, { method: "POST", body: body(new FormData(form)) });
      say(out, r.message, true);
      form.reset();
    } catch (err) {
      say(out, err.message, false);
    }
    btn.disabled = false;
  });
}
sendForm($("#admissionForm"), "/admissions", (f) => ({ ...Object.fromEntries(f), class: Number(f.get("class")) }));
sendForm($("#contactForm"), "/messages", (f) => Object.fromEntries(f));

// visitor counter
if ($("#visits")) {
  api("/visitors", { method: "POST" })
    .then((r) => { $("#visits").textContent = String(r.visitors).padStart(6, "0"); })
    .catch(() => {});
}
