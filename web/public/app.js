import { $, $$, api, esc, errorBox, rawBlock, initTabs } from "./common.js";
import { demoFields, fieldsBySection, suggestedValue, validateFields } from "/lib/fields.js";

let price = null;
let page = 1;

initTabs((tab) => tab === "saved" && loadSaved());
refreshBalance();
initCatalog();

/* ------------------------------------------------------------- balance */
async function refreshBalance() {
  const r = await api("/synthetic/balance");
  if (!r.ok) return ($("#balance").innerHTML = `<span class="pill bad">balance: ${esc(r.data?.error ?? r.status)}</span>`);
  price = r.data.price_per_document_usd;
  $("#balance").innerHTML = `<span class="pill">Balance $${r.data.balance_usd}${r.data.unmetered ? " | unmetered" : ""}</span>
    <span class="pill gray">$${price} per document | covers ${r.data.documents_affordable}</span>`;
}

/* ------------------------------------------------------------- catalog */
async function initCatalog() {
  const f = await api("/synthetic/templates/facets");
  if (f.ok) {
    for (const c of f.data.countries) $("#f-country").append(new Option(`${c.value} (${c.count})`, c.value));
    for (const t of f.data.types) $("#f-type").append(new Option(`${t.label} (${t.count})`, t.value));
  }
  let timer;
  ["#f-country", "#f-type", "#f-avail"].forEach((s) => $(s).addEventListener("change", () => loadTemplates(1)));
  $("#f-q").addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(() => loadTemplates(1), 300); });
  $("#grid").addEventListener("click", (e) => {
    const el = e.target.closest(".tpl");
    if (el && !el.classList.contains("off")) openTemplate(el.dataset.slug);
  });
  $("#pager").addEventListener("click", (e) => e.target.dataset.page && loadTemplates(Number(e.target.dataset.page)));
  loadTemplates(1);
}

async function loadTemplates(p) {
  page = p;
  const qs = new URLSearchParams({ page, per_page: 48 });
  if ($("#f-country").value) qs.set("country", $("#f-country").value);
  if ($("#f-type").value) qs.set("type", $("#f-type").value);
  if ($("#f-q").value.trim()) qs.set("q", $("#f-q").value.trim());
  $("#grid").innerHTML = '<p class="hint">Loading...</p>';
  const r = await api("/synthetic/templates?" + qs);
  if (!r.ok) return ($("#grid").innerHTML = errorBox(r));

  const onlyAvail = $("#f-avail").checked;
  const list = r.data.data.filter((t) => !onlyAvail || t.available);
  $("#grid").innerHTML =
    list.map((t) => `
      <div class="tpl ${t.available ? "" : "off"}" data-slug="${esc(t.slug)}">
        <img loading="lazy" src="${esc(t.preview_image)}" alt="">
        <b>${esc(t.title)}</b>
        <small>${esc(t.type_label)} | ${esc(t.country)}</small>
        ${t.available ? "" : '<span class="pill gray">coming soon</span>'}
      </div>`).join("") || '<p class="hint">No templates match these filters.</p>';
  const { current_page: cur, last_page: last, total } = r.data;
  $("#pager").innerHTML = `
    <button class="btn secondary small" ${cur <= 1 ? "disabled" : ""} data-page="${cur - 1}"><- Prev</button>
    page ${cur} of ${last} | ${total} templates
    <button class="btn secondary small" ${cur >= last ? "disabled" : ""} data-page="${cur + 1}">Next -></button>`;
}

/* -------------------------------------------------------------- studio */
let lastJobId = null; // the preview a new generate would correct (replaces_job_id)

async function openTemplate(slug) {
  $("#browse").hidden = true;
  const studio = $("#studio");
  studio.hidden = false;
  studio.innerHTML = '<p class="hint">Loading template...</p>';
  lastJobId = null;

  const r = await api(`/synthetic/templates/${encodeURIComponent(slug)}`);
  if (!r.ok) return (studio.innerHTML = `<button class="back"><- All templates</button>${errorBox(r)}`) && bindBack();
  const t = r.data;

  studio.innerHTML = `
    <button class="back"><- All templates</button>
    <div class="studio">
      <form class="card" id="gen-form" novalidate>
        <h2>${esc(t.title)}</h2>
        <p class="hint">${esc(t.type_label)} | ${esc(t.country)} | <code class="ep">GET /synthetic/templates/${esc(t.slug)}</code></p>
        ${t.designs?.length ? `<label>Design</label><div class="designs">${t.designs.map((d) => `
          <label><input type="radio" name="__design" value="${d.id}" ${d.is_default ? "checked" : ""}>
          <img src="${esc(d.preview_image)}" alt="" loading="lazy">${esc(d.name)}</label>`).join("")}</div>` : ""}
        ${fieldsBySection(t).map((s) => `
          <fieldset><legend>${esc(s.title)}</legend>
            ${s.description ? `<p class="hint">${esc(s.description)}</p>` : ""}
            <div class="fgrid">${s.fields.map(fieldHtml).join("")}</div>
          </fieldset>`).join("")}
        <button type="button" class="btn secondary" id="fill">Fill sample values</button>
        <ul class="problems" id="problems"></ul>
        <label style="font-weight:400"><input type="checkbox" id="replaces" disabled> This corrects my last preview (<code>replaces_job_id</code>)</label>
        <button class="btn" id="go">Generate preview${price != null ? ` | $${price}` : ""}</button>
        <p class="warn">Every preview is charged, including corrections. Finalizing is free.</p>
      </form>
      <div class="card" id="job"><h2>Preview</h2><p class="hint">Fill in the form and generate. The watermarked preview appears here.</p></div>
    </div>`;
  bindBack();

  const form = $("#gen-form");
  $("#fill").addEventListener("click", () => {
    const sample = demoFields(t);
    for (const f of t.fields) {
      const el = form.elements[f.name];
      if (el && f.input !== "image" && sample[f.name] !== undefined) el.value = sample[f.name];
    }
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fields = await collect(form, t);
    // Required image fields with no upload: the demo uses a placeholder (as in the CLI).
    for (const f of t.fields) if (f.input === "image" && f.required && !fields[f.name]) fields[f.name] = demoFields(t)[f.name];

    const problems = validateFields(t, fields);
    $("#problems").innerHTML = problems.map((p) => `<li>${esc(p)}</li>`).join("");
    if (problems.length) return;

    const replaces = $("#replaces").checked ? lastJobId : undefined;
    if (!confirm(`Generate a watermarked preview of "${t.title}"?\nThis is charged${price != null ? ` $${price}` : ""}.`)) return;

    const design = form.querySelector("input[name=__design]:checked");
    $("#go").disabled = true;
    const g = await api("/synthetic/generate", {
      json: { template: t.slug, fields, design_id: design ? Number(design.value) : undefined, replaces_job_id: replaces },
    });
    refreshBalance();
    if (!g.ok) {
      $("#go").disabled = false;
      const extra = g.data?.missing || g.data?.errors;
      return ($("#job").innerHTML = `<h2>Preview</h2>${errorBox(g)}${extra ? `<pre>${esc(JSON.stringify(extra, null, 2))}</pre>` : ""}${rawBlock(g)}`);
    }
    lastJobId = g.data.job_id;
    $("#replaces").disabled = false;
    await pollJob(g.data);
    $("#go").disabled = false;
  });
}

function bindBack() {
  $("#studio .back").addEventListener("click", () => {
    $("#studio").hidden = true;
    $("#browse").hidden = false;
  });
}

function fieldHtml(f) {
  const w = f.width === "half" ? "w-half" : f.width === "third" ? "w-third" : "";
  const req = f.required ? " *" : "";
  const note = [f.format, f.help].filter(Boolean).join(" | ");
  let ctl;
  if (f.input === "select") {
    ctl = `<select name="${esc(f.name)}">${f.required ? "" : '<option value="">-</option>'}${(f.options ?? [])
      .map((o) => `<option value="${esc(o.value)}" ${String(o.value) === String(f.default ?? "") ? "selected" : ""}>${esc(o.label)}</option>`).join("")}</select>`;
  } else if (f.input === "image") {
    ctl = `<input type="file" name="${esc(f.name)}" accept="image/png,image/jpeg">`;
  } else {
    ctl = `<input type="text" name="${esc(f.name)}" placeholder="${esc(suggestedValue(f))}" value="${esc(f.default ?? "")}">`;
  }
  return `<div class="${w}"><label>${esc(f.label)}${req}${note ? ` <small>${esc(note)}</small>` : ""}</label>${ctl}</div>`;
}

async function collect(form, t) {
  const out = {};
  for (const f of t.fields) {
    const el = form.elements[f.name];
    if (!el) continue;
    if (f.input === "image") {
      if (el.files[0]) out[f.name] = await new Promise((ok) => { const r = new FileReader(); r.onload = () => ok(r.result); r.readAsDataURL(el.files[0]); });
    } else if (el.value.trim() !== "") out[f.name] = el.value.trim();
  }
  return out;
}

async function pollJob(started) {
  const box = $("#job");
  const head = `<h2>Preview</h2><div class="meta">job ${esc(started.job_id)} | charged $${started.charged_usd}${started.duplicate ? " | duplicate of an identical recent request" : ""} | finalize before ${esc(started.hold_expires)}</div>`;
  const t0 = Date.now();
  for (;;) {
    const j = await api(`/synthetic/generate/${started.job_id}`);
    if (!j.ok) return (box.innerHTML = head + errorBox(j) + rawBlock(j));
    if (j.data.status === "done" || j.data.status === "error") return showJob(head, j);
    box.innerHTML = `${head}<div class="summary"><b>${esc(j.data.status)}</b>... ${Math.round((Date.now() - t0) / 1000)} s (most previews take under a minute)</div>`;
    await new Promise((r) => setTimeout(r, 4000));
  }
}

function showJob(head, j) {
  const box = $("#job");
  const d = j.data;
  if (d.status === "error") {
    return (box.innerHTML = `${head}<div class="summary bad"><b class="big">Generation failed</b><br>${esc(d.error ?? "")}</div>${rawBlock(j)}`);
  }
  const url = d.finalized ? d.download_url : d.preview_url;
  box.innerHTML = `${head}
    <div class="summary"><b class="big">${d.finalized ? "Finalized" : "Preview ready"}</b>
      <br>${d.finalized ? "Unwatermarked file. Download it now; the link is temporary." : "Watermarked. Check it, then finalize, or fix the form and generate a correction."}</div>
    <img class="doc" src="${esc(url)}" alt="">
    <div class="actions">
      ${d.finalized
        ? `<a class="btn" href="${esc(url)}" target="_blank" rel="noopener" style="text-align:center;text-decoration:none">Download file</a>`
        : `<button class="btn" id="fin">Finalize (free)</button>`}
    </div>
    ${rawBlock(j)}`;
  const fin = $("#fin");
  if (fin) fin.addEventListener("click", async () => {
    fin.disabled = true;
    const f = await api(`/synthetic/generate/${d.job_id}/finalize`, { method: "POST" });
    if (!f.ok) { fin.disabled = false; return box.insertAdjacentHTML("beforeend", errorBox(f)); }
    showJob(head, await api(`/synthetic/generate/${d.job_id}`));
  });
}

/* --------------------------------------------------------------- saved */
async function loadSaved() {
  const list = $("#saved-list");
  list.innerHTML = '<p class="hint">Loading...</p>';
  const r = await api("/synthetic/saved");
  if (!r.ok) return (list.innerHTML = errorBox(r));
  if (!r.data.data.length) return (list.innerHTML = '<p class="hint">Nothing saved yet. Generate a document first.</p>');
  list.innerHTML = r.data.data.map((d) => `
    <div class="card" data-id="${d.id}">
      ${d.thumb ? `<img src="${esc(d.thumb)}" alt="" data-act="open">` : ""}
      <b>${esc(d.template_title ?? d.template)}</b>
      <div class="hint" style="margin:2px 0 6px">${esc(d.country ?? "")} | ${esc(String(d.created_at).slice(0, 16).replace("T", " "))}</div>
      <span class="pill ${d.clean ? "" : "gray"}">${d.clean ? "final" : "preview"}</span>
      <div class="actions" style="margin-top:8px">
        <button class="btn secondary small" data-act="open">Open</button>
        <button class="btn secondary small" data-act="fields">Fields</button>
        <button class="btn secondary small" data-act="delete">Delete</button>
      </div>
      <pre hidden></pre>
    </div>`).join("");
}

$("#saved-list").addEventListener("click", async (e) => {
  const act = e.target.dataset.act;
  const card = e.target.closest("[data-id]");
  if (!act || !card) return;
  const id = card.dataset.id;
  if (act === "open") window.open(`/api/synthetic/saved/${id}/image`, "_blank");
  if (act === "fields") {
    const r = await api(`/synthetic/saved/${id}`);
    const pre = $("pre", card);
    pre.hidden = !pre.hidden;
    pre.textContent = JSON.stringify(r.ok ? r.data.fields : r.data, null, 2);
  }
  if (act === "delete" && confirm("Delete this saved document?")) {
    const r = await api(`/synthetic/saved/${id}`, { method: "DELETE" });
    r.ok ? card.remove() : alert(r.data?.message ?? r.data?.error ?? r.status);
  }
});
