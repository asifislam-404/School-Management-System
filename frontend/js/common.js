// helpers used by every page (api calls, escaping, grades, marksheet table, dialogs)

async function api(path, opts = {}) {
  const res = await fetch("/api" + path, {
    method: opts.method || "GET",
    headers: opts.body ? { "Content-Type": "application/json" } : {},
    body: opts.body ? JSON.stringify(opts.body) : undefined,
    credentials: "same-origin",
  });
  let data = null;
  try { data = await res.json(); } catch (e) { /* no body */ }
  if (!res.ok) {
    const err = new Error((data && data.error) || "Request failed (" + res.status + ")");
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

function esc(v) {
  return String(v ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function two(n) { return String(n).padStart(2, "0"); }

function nth(n) {
  const s = ["th", "st", "nd", "rd"], v = n % 100;
  return n + (s[(v - 20) % 10] || s[v] || s[0]);
}

function niceDate(iso) {
  const d = new Date(iso + "T00:00:00");
  if (isNaN(d)) return iso;
  return d.toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

// first letter of first and last word, "Md." skipped
function initials(name) {
  const w = String(name).replace(/^(Md\.|Mst\.|Mr\.|Mrs\.)\s*/i, "").split(/\s+/).filter(Boolean);
  return ((w[0] || "?")[0] + (w.length > 1 ? w[w.length - 1][0] : "")).toUpperCase();
}

// GPA scale used by the education boards
const GRADE_SCALE = [
  [80, 100, "A+", "5.00"], [70, 79, "A", "4.00"], [60, 69, "A-", "3.50"],
  [50, 59, "B", "3.00"], [40, 49, "C", "2.00"], [33, 39, "D", "1.00"], [0, 32, "F", "0.00"],
];
function gradeFor(marks) {
  const row = GRADE_SCALE.find(([lo]) => marks >= lo);
  return row ? row[2] : "F";
}
function gradeTag(g) {
  const cls = g === "F" ? "fail" : g === "A+" ? "top" : "";
  return `<span class="gr ${cls}">${esc(g)}</span>`;
}

// marksheet for one exam, with links to switch between exams
function marksheet(results, active = 0) {
  if (!results || !results.length) return `<p class="muted">No marks have been entered yet.</p>`;
  const r = results[active];
  const switcher = results.length > 1 ? `
    <p class="exam-switch no-print">Exam:
      ${results.map((x, i) => i === active
        ? `<strong>${esc(x.exam)} (${esc(x.held)})</strong>`
        : `<a href="#" data-exam="${i}">${esc(x.exam)} (${esc(x.held)})</a>`).join(" &middot; ")}
    </p>` : "";
  const rows = r.subjects.map((s, i) => `
    <tr>
      <td>${i + 1}</td>
      <td>${esc(s.subject)}</td>
      <td class="c">100</td>
      <td class="c"><b>${s.obtained}</b></td>
      <td class="c">${gradeTag(s.grade)}</td>
      <td class="c">${s.point.toFixed(2)}</td>
    </tr>`).join("");
  return `${switcher}
    <table class="sheet">
      <caption>${esc(r.exam)}, ${esc(r.held)}</caption>
      <thead><tr><th>SL</th><th>Subject</th><th class="c">Full marks</th><th class="c">Obtained</th><th class="c">Grade</th><th class="c">Point</th></tr></thead>
      <tbody>${rows}</tbody>
      <tfoot>
        <tr><td></td><td>Total</td><td class="c">${r.full_marks}</td><td class="c"><b>${r.total}</b></td><td class="c">${gradeTag(r.grade)}</td><td class="c"><b>${r.gpa.toFixed(2)}</b></td></tr>
      </tfoot>
    </table>
    <p class="sheet-note">
      Percentage: <b>${r.percentage}%</b> &nbsp;|&nbsp;
      Merit position: <b>${r.position ? nth(r.position) : "-"}</b> of ${r.class_size} &nbsp;|&nbsp;
      Result: <b class="${r.passed ? "pass" : "fail"}">${r.passed ? "Passed" : "Failed"}</b>
    </p>`;
}
function wireExamLinks(box, redraw) {
  $$("[data-exam]", box).forEach((a) => a.addEventListener("click", (e) => {
    e.preventDefault();
    redraw(+a.dataset.exam);
  }));
}

// dialogs: <div class="dlg"> ... </div>
function openDlg(d) {
  d.classList.add("show");
  document.body.classList.add("locked");
  const f = d.querySelector("input, select, button");
  if (f) f.focus();
}
function closeDlg(d) {
  d.classList.remove("show");
  if (!$(".dlg.show")) document.body.classList.remove("locked");
}
document.addEventListener("click", (e) => {
  if (e.target.classList.contains("dlg")) closeDlg(e.target);
  const x = e.target.closest("[data-close]");
  if (x) closeDlg(x.closest(".dlg"));
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") $$(".dlg.show").forEach(closeDlg);
});

function say(el, text, ok) {
  el.textContent = text;
  el.className = "msg " + (ok ? "ok" : "bad");
}

// small message at the bottom of the screen
let flashTimer;
function flash(text, ok = true) {
  let f = $("#flash");
  if (!f) {
    f = document.createElement("div");
    f.id = "flash";
    f.setAttribute("role", "status");
    document.body.appendChild(f);
  }
  f.textContent = text;
  f.className = "on " + (ok ? "ok" : "bad");
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => (f.className = ""), 2800);
}
