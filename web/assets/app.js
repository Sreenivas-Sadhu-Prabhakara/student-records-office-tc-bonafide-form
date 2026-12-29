/* Student Records Office: the local interface.
 *
 * Every rule lives in the Go package behind /api: what may be issued, what a
 * document says, what a check code means. This file reads the answers and
 * draws them. Everything typed by the office goes into the page with
 * textContent, never as markup. */
(function () {
  "use strict";

  var state = null;
  var editingYear = null; // the school year being edited, or null for a new one
  var selected = "";      // the student open under Students & grades

  function byId(id) { return document.getElementById(id); }
  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return byId(id).value.trim(); }
  function setVal(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (r) {
      return r.json().then(function (p) { return { ok: r.ok, status: r.status, body: p }; },
        function () { return { ok: false, status: r.status, body: { error: "the tool answered " + r.status } }; });
    }, function () { return { ok: false, status: 0, body: { error: "the tool is not running: start it again and reload" } }; });
  }

  function option(value, label) { var o = el("option", "", label); o.value = value; return o; }

  function nameOf(s) {
    if (state.school.country === "PH" && s.lastName) return (s.lastName.toUpperCase() + ", " + s.firstName + " " + (s.middleName || "")).trim();
    return [s.firstName, s.middleName, s.lastName].filter(Boolean).join(" ");
  }
  function student(id) { return state.students.filter(function (s) { return s.id === id; })[0]; }
  function kindInfo(code) { return state.kinds.filter(function (k) { return k.code === code; })[0]; }
  function kindTitle(code) {
    var k = kindInfo(code);
    return k ? k.title : code;
  }
  function key(s) { return String(s || "").toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); }

  /* A 409 means: allowed, but look at this first. Show the list and a button
     that sends the same request again with confirm set. */
  function askConfirm(boxId, conf, label, again) {
    var box = byId(boxId);
    clear(box);
    box.appendChild(el("p", "", conf.message));
    var ul = el("ul");
    (conf.items || []).forEach(function (i) { ul.appendChild(el("li", "", i)); });
    box.appendChild(ul);
    var b = el("button", "btn primary", label);
    b.type = "button";
    b.addEventListener("click", function () { box.hidden = true; again(); });
    var c = el("button", "btn ghost", "Cancel");
    c.type = "button";
    c.addEventListener("click", function () { box.hidden = true; });
    var row = el("div", "btnrow"); row.appendChild(b); row.appendChild(c);
    box.appendChild(row);
    box.hidden = false;
  }

  /* ---------- document preview (same structure as the print page) ---------- */
  function renderDoc(doc) {
    var box = el("div", "preview");
    box.appendChild(el("h3", "", doc.title + (doc.serial ? " · " + doc.serial : "")));
    if (doc.formNote) box.appendChild(el("p", "formnote", doc.formNote));
    box.appendChild(el("p", "formnote", doc.school.name + (doc.issuedOn ? " · issued " + doc.issuedOn : "")));
    if (doc.banner) box.appendChild(el("p", "banner", doc.banner));
    doc.paragraphs.forEach(function (p) { box.appendChild(el("p", "", p)); });
    if (doc.fields.length) {
      var dl = el("dl");
      doc.fields.forEach(function (f, i) { dl.appendChild(el("dt", "", (i + 1) + ". " + f.label)); dl.appendChild(el("dd", "", f.value)); });
      box.appendChild(dl);
    }
    doc.tables.forEach(function (t) {
      var wrap = el("div", "gtwrap");
      wrap.tabIndex = 0;
      var table = el("table", "gt");
      if (t.caption) table.appendChild(el("caption", "", t.caption));
      var tr = el("tr");
      t.head.forEach(function (h) { var th = el("th", "", h); th.scope = "col"; tr.appendChild(th); });
      var thead = el("thead"); thead.appendChild(tr); table.appendChild(thead);
      var tb = el("tbody");
      t.rows.forEach(function (r) { var row = el("tr"); r.forEach(function (c) { row.appendChild(el("td", "", c)); }); tb.appendChild(row); });
      table.appendChild(tb);
      wrap.appendChild(table);
      t.foot.forEach(function (f) { wrap.appendChild(el("p", "small", f)); });
      box.appendChild(wrap);
    });
    if (doc.signatories.length) {
      box.appendChild(el("p", "small", "Signed by: " + doc.signatories.map(function (s) { return s.role + (s.name ? " (" + s.name + ")" : ""); }).join(" · ")));
    }
    box.appendChild(el("p", "small", doc.footnote));
    return box;
  }

  /* ---------- tabs ---------- */
  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (t) { t.setAttribute("aria-pressed", t.getAttribute("data-tab") === name ? "true" : "false"); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  tabs.forEach(function (t) { t.addEventListener("click", function () { show(t.getAttribute("data-tab")); }); });

  /* ---------- load ---------- */
  function load() {
    return api("GET", "api/state").then(function (r) {
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      state = r.body;
      byId("layout-note").textContent = state.layoutNote + " Rates and rules this tool could not source are marked in the README.";
      byId("data-file").textContent = state.dataFile;
      document.querySelectorAll(".in-only").forEach(function (n) { n.hidden = state.school.country !== "IN"; });
      document.querySelectorAll(".ph-only").forEach(function (n) { n.hidden = state.school.country !== "PH"; });
      fillSchool();
      fillIssue();
      fillRegister();
      fillStudents();
    });
  }

  /* ---------- school ---------- */
  var schoolMap = { country: "sc-country", name: "sc-name", address: "sc-address", authority: "sc-authority", idLabel: "sc-idlabel",
    id: "sc-id", head: "sc-head", headTitle: "sc-headtitle", registrar: "sc-registrar", phone: "sc-phone", email: "sc-email" };
  function fillSchool() {
    Object.keys(schoolMap).forEach(function (k) { setVal(schoolMap[k], state.school[k]); });
    byId("sc-cbse").checked = !!state.school.cbse;
  }
  byId("school-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = {};
    Object.keys(schoolMap).forEach(function (k) { body[k] = val(schoolMap[k]); });
    body.cbse = byId("sc-cbse").checked;
    api("PUT", "api/school", body).then(function (r) {
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash("School details saved.", "ok");
      load();
    });
  });

  /* ---------- issue ---------- */
  function activeTC(studentId) {
    return state.register.filter(function (d) { return d.kind === "tc" && d.op === "issue" && d.studentId === studentId && !d.cancelled && !d.supersededBy; })[0];
  }
  function fillIssue() {
    var blocked = byId("issue-blocked");
    var ready = state.school.name && state.kinds.length;
    blocked.hidden = !!ready;
    blocked.textContent = ready ? "" : "Fill in the school's name and country under School & data first, then add a student.";
    byId("issue-form").hidden = !ready;
    var kind = byId("i-kind"), st = byId("i-student");
    var k0 = kind.value, s0 = st.value;
    clear(kind);
    state.kinds.forEach(function (k) { kind.appendChild(option(k.code, k.title + (k.formNote ? " · " + k.formNote : ""))); });
    if (k0 && kindInfo(k0)) kind.value = k0;
    clear(st);
    st.appendChild(option("", state.students.length ? "Choose a student" : "No students yet: add one under Students & grades"));
    state.students.forEach(function (s) { st.appendChild(option(s.id, nameOf(s) + " · born " + s.dob + (s.admissionNo ? " · " + s.admissionNo : "") + (s.lrn ? " · LRN " + s.lrn : ""))); });
    if (s0 && student(s0)) st.value = s0;
    byId("i-ph-note").hidden = state.school.country !== "PH";
    issueDepends(false);
  }
  // Fields that depend on the kind and the student are rebuilt when either changes.
  function issueDepends(reset) {
    var k = kindInfo(byId("i-kind").value), s = student(byId("i-student").value);
    var year = byId("i-year"), sup = byId("i-supersedes"), y0 = year.value, sup0 = sup.value;
    clear(year);
    year.appendChild(option("", s ? (s.years.length ? "Choose the school year" : "No school years recorded for this student") : "Choose a student first"));
    if (s) s.years.slice().sort(function (a, b) { return a.schoolYear < b.schoolYear ? 1 : -1; }).forEach(function (y) {
      year.appendChild(option(y.schoolYear, y.schoolYear + " · " + y.level + (y.otherSchool ? " · " + y.otherSchool : "")));
    });
    clear(sup);
    sup.appendChild(option("", "Nothing: this is a new original"));
    if (k && s) state.register.forEach(function (d) {
      if (d.op === "issue" && d.kind === k.code && d.studentId === s.id && !d.cancelled && !d.supersededBy) sup.appendChild(option(d.serial, d.serial + " issued " + d.issuedOn + (d.scope ? " · " + d.scope : "")));
    });
    if (!reset) { year.value = y0; if (year.value !== y0) year.value = ""; sup.value = sup0; if (sup.value !== sup0) sup.value = ""; }
    var cert = k && k.needsPurpose, left = s && activeTC(s.id);
    byId("i-year-field").hidden = !(k && k.perYear) || (cert && !!left);
    byId("i-tc").hidden = !(k && k.code === "tc");
    byId("i-cert").hidden = !cert;
    byId("i-confirmed-field").hidden = !(k && k.code === "goodmoral");
    byId("i-reason-field").hidden = !sup.value;
    if (reset) { clear(byId("i-result")); byId("i-confirm").hidden = true; }
  }
  byId("i-kind").addEventListener("change", function () { issueDepends(true); });
  byId("i-student").addEventListener("change", function () { issueDepends(true); });
  byId("i-supersedes").addEventListener("change", function () { byId("i-reason-field").hidden = !byId("i-supersedes").value; });

  function issueRequest(confirm) {
    return {
      kind: val("i-kind"), studentId: val("i-student"), schoolYear: byId("i-year-field").hidden ? "" : val("i-year"),
      supersedes: val("i-supersedes"), reason: val("i-reason"), by: val("i-by"), confirm: !!confirm,
      applicationDate: val("i-applied"), leavingDate: val("i-left"), leavingReason: val("i-leaving-reason"),
      promotion: val("i-promotion"), boardExam: val("i-board"), conduct: val("i-conduct"), remarks: val("i-remarks"),
      purpose: val("i-purpose"), confirmedBy: val("i-confirmed")
    };
  }
  byId("i-preview").addEventListener("click", function () {
    api("POST", "api/prepare", issueRequest(true)).then(function (r) {
      var out = byId("i-result"); clear(out);
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash("");
      out.appendChild(el("p", "hint", "Preview only: nothing is recorded yet. The serial shown is the next free one and is fixed when you issue."));
      out.appendChild(renderDoc(r.body.doc));
    });
  });
  function issue(confirm) {
    api("POST", "api/issue", issueRequest(confirm)).then(function (r) {
      var out = byId("i-result"); clear(out);
      if (r.status === 409) { askConfirm("i-confirm", r.body.confirm, "Issue it anyway", function () { issue(true); }); return; }
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash(r.body.serial + " is recorded in the issuance register. Check code " + r.body.checkCode + ".", "ok");
      var a = el("a", "btn primary", "Open " + r.body.serial + " to print it");
      a.href = "doc?serial=" + encodeURIComponent(r.body.serial) + "&print=1";
      a.target = "_blank"; a.rel = "noopener";
      var row = el("div", "btnrow"); row.appendChild(a); out.appendChild(row);
      ["i-applied", "i-left", "i-leaving-reason", "i-promotion", "i-board", "i-conduct", "i-remarks", "i-purpose", "i-confirmed", "i-reason"].forEach(function (id) { setVal(id, ""); });
      load();
    });
  }
  byId("issue-form").addEventListener("submit", function (e) { e.preventDefault(); issue(false); });

  /* ---------- register ---------- */
  var pending = null; // { op, serial }
  function stateText(d) { return d.cancelled ? "cancelled" : d.supersededBy ? "replaced by " + d.supersededBy : "in force"; }
  function fillRegister() {
    var chain = byId("chain-line");
    chain.className = "chain " + (state.chain.ok ? "ok" : "bad");
    chain.textContent = state.chain.ok
      ? "Hash chain checked: all " + state.chain.entries + " register entries follow each other unaltered."
      : "The register's hash chain is BROKEN at " + state.chain.problem + " Nothing more can be recorded; restore the data file from a backup.";
    var docs = state.register, live = docs.filter(function (d) { return !d.cancelled && !d.supersededBy; });
    var counts = byId("reg-counts"); clear(counts);
    [["Documents", docs.length], ["In force", live.length], ["Cancelled or replaced", docs.length - live.length],
      ["Duplicates", docs.filter(function (d) { return d.op === "duplicate"; }).length],
      ["Reprints", docs.reduce(function (n, d) { return n + d.prints - 1; }, 0)]].forEach(function (c) {
      var box = el("div", "c"); box.appendChild(el("div", "n", c[1])); box.appendChild(el("div", "l", c[0])); counts.appendChild(box);
    });
    drawRegister();
    var cbse = state.school.country === "IN" && state.school.cbse;
    byId("cbse-box").hidden = !cbse;
    var list = byId("cbse-list"); clear(list);
    if (cbse) {
      var due = live.filter(function (d) { return d.kind === "tc" && d.op === "issue" && !d.published; });
      if (!due.length) list.appendChild(el("li", "", "Every transfer certificate in force is marked as on the website."));
      due.forEach(function (d) {
        var li = el("li", "", d.serial + " · " + d.studentName + " · issued " + d.issuedOn);
        var b = el("button", "", "Record the website date"); b.type = "button";
        b.addEventListener("click", function () { openAction("publish", d); });
        li.appendChild(b); list.appendChild(li);
      });
    }
  }
  function drawRegister() {
    var f = key(val("reg-filter"));
    var rows = state.register.filter(function (d) { return !f || key(d.serial).indexOf(f) >= 0 || key(d.studentName).indexOf(f) >= 0; });
    var tb = document.querySelector("#reg-table tbody"); clear(tb);
    byId("reg-empty").hidden = state.register.length > 0;
    byId("reg-empty").textContent = "Nothing has been issued yet.";
    if (state.register.length && !rows.length) { byId("reg-empty").hidden = false; byId("reg-empty").textContent = "No document matches that search."; }
    rows.forEach(function (d) {
      var tr = el("tr");
      function td(label, text, cls) { var c = el("td", cls || "", text); c.setAttribute("data-label", label); tr.appendChild(c); return c; }
      td("Serial", d.serial, "mono");
      td("Document", kindTitle(d.kind) + (d.op === "duplicate" ? " (duplicate)" : "") + (d.supersedes ? " (corrects " + d.supersedes + ")" : ""));
      td("Student", d.studentName);
      td("Year", d.scope || "—");
      td("Issued", d.issuedOn);
      var s = td("State", "");
      var chip = el("span", "state " + (d.cancelled || d.supersededBy ? "off" : "on"), stateText(d)); s.appendChild(chip);
      if (d.cancelled) s.appendChild(el("div", "small", "Reason: " + d.cancelled));
      if (d.duplicates.length) s.appendChild(el("div", "small", "Duplicates: " + d.duplicates.join(", ")));
      if (d.published) s.appendChild(el("div", "small", "On website " + d.published));
      td("Prints", d.prints);
      var acts = td("Actions", ""), wrap = el("div", "acts");
      var open = el("a", "", "Open"); open.href = "doc?serial=" + encodeURIComponent(d.serial) + "&print=" + d.prints; open.target = "_blank"; open.rel = "noopener";
      wrap.appendChild(open);
      var active = !d.cancelled && !d.supersededBy;
      if (active) {
        [["reprint", "Reprint"], d.op === "issue" ? ["duplicate", "Duplicate"] : null, ["cancel", "Cancel"]].forEach(function (a) {
          if (!a) return;
          var b = el("button", "", a[1]); b.type = "button";
          b.addEventListener("click", function () { openAction(a[0], d); });
          wrap.appendChild(b);
        });
      }
      acts.appendChild(wrap);
      tb.appendChild(tr);
    });
  }
  byId("reg-filter").addEventListener("input", drawRegister);
  var actionText = {
    reprint: ["Reprint", "A reprint is drawn from the document exactly as issued and carries its print number. Say why another paper is needed."],
    duplicate: ["Issue a duplicate", "For an original that is lost or destroyed. The duplicate repeats the original's content, is marked DUPLICATE and gets its own /D number. The original stays in force: if it turns up, cancel whichever is not wanted."],
    cancel: ["Cancel", "Cancelling withdraws the document. Its number is never reused, and the entry stays in the register."],
    publish: ["Record the website date", "Your own note that the certificate was put on the school website. The tool cannot check it."]
  };
  function openAction(op, d) {
    pending = { op: op, serial: d.serial };
    byId("ra-title").textContent = actionText[op][0] + ": " + d.serial + " (" + d.studentName + ")";
    byId("ra-hint").textContent = actionText[op][1];
    byId("ra-reason-field").hidden = op === "publish";
    byId("ra-date-field").hidden = op !== "publish";
    setVal("ra-reason", ""); setVal("ra-date", "");
    byId("reg-action").hidden = false;
    byId("reg-action").scrollIntoView({ block: "nearest" });
  }
  byId("ra-close").addEventListener("click", function () { byId("reg-action").hidden = true; pending = null; });
  byId("ra-go").addEventListener("click", function () {
    if (!pending) return;
    var p = pending;
    api("POST", "api/action", { op: p.op, serial: p.serial, reason: val("ra-reason"), by: val("ra-by"), date: val("ra-date") }).then(function (r) {
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      byId("reg-action").hidden = true; pending = null;
      var msg = { reprint: "Print " + r.body.print + " of " + r.body.serial + " recorded.", duplicate: r.body.serial + " recorded as a duplicate.",
        cancel: r.body.serial + " is cancelled.", publish: r.body.serial + " marked as on the website." }[p.op];
      flash(msg, "ok");
      if (p.op === "reprint" || p.op === "duplicate") {
        var a = el("a", "", " Open it to print.");
        a.href = "doc?serial=" + encodeURIComponent(r.body.serial) + "&print=" + r.body.print; a.target = "_blank"; a.rel = "noopener";
        byId("flash").appendChild(a);
      }
      load();
    });
  });

  /* ---------- students ---------- */
  var studentMap = { firstName: "s-first", middleName: "s-middle", lastName: "s-last", dob: "s-dob", sex: "s-sex", placeOfBirth: "s-pob",
    father: "s-father", mother: "s-mother", guardian: "s-guardian", admissionNo: "s-adm", admittedOn: "s-admon", admittedClass: "s-admclass",
    nationality: "s-nat", lrn: "s-lrn", apaar: "s-apaar", pen: "s-pen" };
  function fillStudents() {
    var pick = byId("s-pick");
    clear(pick);
    pick.appendChild(option("", "New student"));
    state.students.forEach(function (s) { pick.appendChild(option(s.id, nameOf(s) + " · born " + s.dob)); });
    if (!student(selected)) selected = "";
    pick.value = selected;
    showStudent(false);
  }
  function showStudent(resetYear) {
    var s = student(selected);
    Object.keys(studentMap).forEach(function (k) { setVal(studentMap[k], s ? s[k] : ""); });
    byId("s-form-title").textContent = s ? "Details of " + nameOf(s) + " (" + s.id + ")" : "New student";
    byId("s-save").textContent = s ? "Save corrections" : "Add student";
    byId("s-remove").hidden = !s;
    byId("s-confirm").hidden = true;
    byId("years-box").hidden = !s;
    if (!s) return;
    var list = byId("years-list"); clear(list);
    if (!s.years.length) list.appendChild(el("li", "", "No school years yet. Add the first below."));
    s.years.slice().sort(function (a, b) { return a.schoolYear < b.schoolYear ? -1 : 1; }).forEach(function (y) {
      var scheme = state.schemes.filter(function (x) { return x.code === y.scheme; })[0];
      var li = el("li", "", y.schoolYear + " · " + y.level + (y.section ? " " + y.section : "") + (y.otherSchool ? " · at " + y.otherSchool : "") +
        " · " + (scheme ? scheme.label : y.scheme) + (y.descriptive ? ", descriptive" : "") + " · " + y.subjects.length + " subjects");
      var sg = state.suggest[s.id + " " + y.schoolYear];
      if (sg && !sg.matches) li.appendChild(el("div", "small", "Check: this tool expects " + schemeLabel(sg.scheme) + (sg.descriptive ? ", descriptive" : "") + " here, because " + sg.why + "."));
      var b = el("button", "", "Edit"); b.type = "button";
      b.addEventListener("click", function () { editYear(y); });
      li.appendChild(b); list.appendChild(li);
    });
    var ch = byId("changes-list"); clear(ch);
    if (!s.changes.length) ch.appendChild(el("li", "", "None."));
    s.changes.slice().reverse().forEach(function (c) {
      var what = c.field.indexOf("school year") === 0 ? c.field + " " + c.new : c.field + ": " + (c.old || "(blank)") + " → " + (c.new || "(blank)");
      ch.appendChild(el("li", "", c.at.slice(0, 16).replace("T", " ") + " · " + what));
    });
    if (resetYear) editYear(null);
  }
  function schemeLabel(code) { var s = state.schemes.filter(function (x) { return x.code === code; })[0]; return s ? s.label.toLowerCase() : code; }
  byId("s-pick").addEventListener("change", function () { selected = byId("s-pick").value; showStudent(true); });
  byId("s-new").addEventListener("click", function () { selected = ""; byId("s-pick").value = ""; showStudent(true); });
  byId("s-find").addEventListener("input", function () {
    var f = key(val("s-find")), ul = byId("s-matches"); clear(ul);
    if (!f) return;
    var hits = state.students.filter(function (s) { return key(nameOf(s)).indexOf(f) >= 0 || key(s.admissionNo) === f || (s.lrn && s.lrn.indexOf(f) === 0); });
    if (!hits.length) ul.appendChild(el("li", "", "No student matches."));
    hits.slice(0, 12).forEach(function (s) {
      var li = el("li", "", nameOf(s) + " · born " + s.dob + (s.admissionNo ? " · " + s.admissionNo : ""));
      var b = el("button", "", "Open"); b.type = "button";
      b.addEventListener("click", function () { selected = s.id; byId("s-pick").value = s.id; showStudent(true); clear(ul); setVal("s-find", ""); });
      li.appendChild(b); ul.appendChild(li);
    });
  });
  function saveStudent(confirm) {
    var cur = student(selected), body = {};
    Object.keys(studentMap).forEach(function (k) { body[k] = val(studentMap[k]); });
    if (cur) body.id = cur.id;
    api(cur ? "PUT" : "POST", "api/student", { student: body, confirm: !!confirm }).then(function (r) {
      if (r.status === 409) { askConfirm("s-confirm", r.body.confirm, cur ? "Save the correction anyway" : "Add as a different person", function () { saveStudent(true); }); return; }
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash((cur ? "Corrections saved for " : "Added ") + nameOf(r.body) + ".", "ok");
      selected = r.body.id;
      load().then(function () { showStudent(!cur); });
    });
  }
  byId("student-form").addEventListener("submit", function (e) { e.preventDefault(); saveStudent(false); });
  byId("s-remove").addEventListener("click", function () {
    var s = student(selected);
    if (!s || !window.confirm("Remove " + nameOf(s) + " from the master? This is only allowed if nothing was ever issued to them.")) return;
    api("DELETE", "api/student?id=" + encodeURIComponent(s.id)).then(function (r) {
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash("Removed.", "ok"); selected = ""; load();
    });
  });

  /* ---------- year editor ---------- */
  function fillSchemes() {
    var sel = byId("y-scheme"), cur = sel.value;
    clear(sel);
    state.schemes.forEach(function (s) { sel.appendChild(option(s.code, s.label)); });
    if (cur) sel.value = cur;
  }
  function periods() { var s = state.schemes.filter(function (x) { return x.code === byId("y-scheme").value; })[0]; return s ? s.periods : []; }
  function subjectBlock(sub) {
    var box = el("div", "subj" + (byId("y-scheme").value === "semesters" ? "" : " nosem"));
    var n = document.querySelectorAll("#y-subjects .subj").length + 1;
    function input(label, value, cls, mode) {
      var f = el("div", "field " + (cls || "")), id = "sub" + n + "-" + label.replace(/\W/g, "");
      var l = el("label", "", label); l.htmlFor = id;
      var i = document.createElement("input"); i.id = id; i.value = value || ""; if (mode) i.inputMode = mode;
      f.appendChild(l); var w = el("div", "inp"); w.appendChild(i); f.appendChild(w);
      return { field: f, input: i };
    }
    var top = el("div", "top");
    var name = input("Learning area " + n, sub.name);
    name.input.className = "s-name";
    top.appendChild(name.field);
    var semf = el("div", "field semf"), sid = "sub" + n + "-sem";
    var sl = el("label", "", "Semester"); sl.htmlFor = sid;
    var sem = document.createElement("select"); sem.id = sid; sem.className = "s-sem";
    sem.appendChild(option("", "Choose")); sem.appendChild(option("1", "Semester 1")); sem.appendChild(option("2", "Semester 2"));
    sem.value = sub.semester ? String(sub.semester) : "";
    semf.appendChild(sl); semf.appendChild(sem); top.appendChild(semf);
    var rm = el("button", "rm", "Remove"); rm.type = "button";
    rm.setAttribute("aria-label", "Remove learning area " + n);
    rm.addEventListener("click", function () { box.remove(); });
    top.appendChild(rm);
    box.appendChild(top);
    var g = el("div", "grades");
    var mode = byId("y-desc").checked ? "text" : "decimal";
    periods().forEach(function (p, i) { var x = input(p, (sub.periods || [])[i], "", mode); x.input.className = "s-period"; g.appendChild(x.field); });
    var fin = input("Final", sub.final, "", mode); fin.input.className = "s-final"; g.appendChild(fin.field);
    var rem = input("Remarks", sub.remarks); rem.input.className = "s-remarks"; g.appendChild(rem.field);
    box.appendChild(g);
    byId("y-subjects").appendChild(box);
  }
  function readSubjects(keepPeriods) {
    return Array.prototype.map.call(document.querySelectorAll("#y-subjects .subj"), function (b) {
      return {
        name: b.querySelector(".s-name").value.trim(),
        semester: parseInt(b.querySelector(".s-sem").value, 10) || 0,
        periods: keepPeriods ? Array.prototype.map.call(b.querySelectorAll(".s-period"), function (i) { return i.value.trim(); }) : [],
        final: b.querySelector(".s-final").value.trim(),
        remarks: b.querySelector(".s-remarks").value.trim()
      };
    });
  }
  function drawSubjects(subjects) { clear(byId("y-subjects")); subjects.forEach(subjectBlock); }
  // A change of grading periods clears the period grades: a Q3 grade is not a Term 3 grade.
  byId("y-scheme").addEventListener("change", function () {
    var subs = readSubjects(false), had = readSubjects(true).some(function (s) { return s.periods.some(Boolean); });
    drawSubjects(subs);
    if (had) flash("The period grades were cleared because the grading periods changed. Subject names and finals are kept.", "bad");
    suggest();
  });
  byId("y-desc").addEventListener("change", function () { drawSubjects(readSubjects(true)); });
  function editYear(y) {
    fillSchemes();
    editingYear = y ? y.schoolYear : null;
    byId("y-title").textContent = y ? "Edit " + y.schoolYear : "Add a school year";
    setVal("y-sy", y ? y.schoolYear : ""); byId("y-sy").readOnly = !!y;
    setVal("y-level", y && y.level); setVal("y-section", y && y.section); setVal("y-adviser", y && y.adviser);
    setVal("y-other", y && y.otherSchool); setVal("y-otherid", y && y.otherSchoolId);
    byId("y-scheme").value = y ? y.scheme : state.schemes[0].code;
    byId("y-desc").checked = !!(y && y.descriptive);
    setVal("y-ga", y && y.generalAverage); setVal("y-remarks", y && y.remarks);
    setVal("y-days", y && y.daysOfSchool !== null ? y.daysOfSchool : ""); setVal("y-present", y && y.daysPresent !== null ? y.daysPresent : "");
    byId("y-remove").hidden = !y;
    byId("y-confirm").hidden = true;
    drawSubjects(y ? y.subjects : [{}]);
    suggest();
  }
  function suggest() {
    var out = byId("y-suggest");
    out.textContent = "";
    if (!val("y-sy") || !val("y-level")) return;
    api("GET", "api/suggest?year=" + encodeURIComponent(val("y-sy")) + "&level=" + encodeURIComponent(val("y-level"))).then(function (r) {
      if (!r.ok || !r.body.known) return;
      var s = r.body.suggestion, ok = s.scheme === byId("y-scheme").value && s.descriptive === byId("y-desc").checked;
      out.textContent = (ok ? "Matches what this tool expects: " : "Check: this tool expects ") + schemeLabel(s.scheme) + (s.descriptive ? ", descriptive entries" : "") +
        ", because " + s.why + ". The school decides; this is not enforced.";
    });
  }
  ["y-sy", "y-level"].forEach(function (id) { byId(id).addEventListener("change", suggest); });
  byId("y-desc").addEventListener("change", suggest);
  byId("y-addsub").addEventListener("click", function () { subjectBlock({}); });
  byId("y-clear").addEventListener("click", function () { editYear(null); });
  function whole(id, what) {
    var v = val(id);
    if (v === "") return null;
    if (!/^\d+$/.test(v)) throw new Error(what + " \"" + v + "\" must be a whole number with no commas or spaces");
    return parseInt(v, 10);
  }
  function saveYear(confirm) {
    var s = student(selected);
    if (!s) return;
    var y;
    try {
      y = { schoolYear: val("y-sy"), level: val("y-level"), section: val("y-section"), otherSchool: val("y-other"), otherSchoolId: val("y-otherid"),
        scheme: val("y-scheme"), descriptive: byId("y-desc").checked, subjects: readSubjects(true), generalAverage: val("y-ga"),
        remarks: val("y-remarks"), daysOfSchool: whole("y-days", "School days"), daysPresent: whole("y-present", "Days present"), adviser: val("y-adviser") };
    } catch (err) { flash(err.message, "bad"); return; }
    if (!editingYear && s.years.some(function (x) { return x.schoolYear === y.schoolYear; })) {
      flash(y.schoolYear + " is already recorded for this student: use its Edit button so the existing grades are not replaced unseen.", "bad");
      return;
    }
    api("PUT", "api/year", { studentId: s.id, year: y, confirm: !!confirm }).then(function (r) {
      if (r.status === 409) { askConfirm("y-confirm", r.body.confirm, "Save the change anyway", function () { saveYear(true); }); return; }
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash(y.schoolYear + " saved for " + nameOf(s) + ".", "ok");
      load().then(function () { showStudent(true); });
    });
  }
  byId("year-form").addEventListener("submit", function (e) { e.preventDefault(); saveYear(false); });
  byId("y-remove").addEventListener("click", function () {
    var s = student(selected);
    if (!s || !editingYear || !window.confirm("Remove school year " + editingYear + "?")) return;
    api("DELETE", "api/year?studentId=" + encodeURIComponent(s.id) + "&schoolYear=" + encodeURIComponent(editingYear)).then(function (r) {
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash("Removed " + editingYear + ".", "ok"); load().then(function () { showStudent(true); });
    });
  });

  /* ---------- verify ---------- */
  byId("verify-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("GET", "api/verify?code=" + encodeURIComponent(val("v-code"))).then(function (r) {
      var out = byId("v-result"); clear(out);
      if (!r.ok) { flash(r.body.error, "bad"); return; }
      flash("");
      var v = r.body, box = el("div", "verdict");
      box.setAttribute("data-outcome", v.outcome);
      box.setAttribute("data-active", v.status && !v.status.cancelled && !v.status.supersededBy ? "true" : "false");
      box.appendChild(el("h3", "", v.headline));
      box.appendChild(el("p", "", v.detail));
      if (v.status) {
        var st = v.status;
        box.appendChild(el("p", "small", kindTitle(st.kind) + " · " + st.studentName + " · issued " + st.issuedOn + " · " + stateText(st) +
          (st.cancelled ? " (reason: " + st.cancelled + ")" : "") + " · " + st.prints + " print(s) recorded" +
          (st.duplicates.length ? " · duplicates issued: " + st.duplicates.join(", ") : "") + (st.of ? " · duplicate of " + st.of : "")));
      }
      out.appendChild(box);
      if (v.doc) { out.appendChild(el("p", "hint", "The record as issued. Compare it with the paper line by line:")); out.appendChild(renderDoc(v.doc)); }
    });
  });

  load();
})();
