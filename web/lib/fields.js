/**
 * Helpers for template forms. Plain JavaScript with no Node or DOM imports: the CLI
 * and the browser page both use it (the web server serves it at /lib/fields.js).
 */

/** 1x1 white PNG. The demo uses it for required image fields (signature, photo) when you give none. */
export const PLACEHOLDER_PNG =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=";

/** A field's suggested value: example -> default -> placeholder -> first option. */
export function suggestedValue(f) {
  const v = f.example ?? f.default ?? f.placeholder ?? f.options?.[0]?.value;
  return v === undefined || v === null ? "" : String(v);
}

/**
 * Sample values for a template, enough to generate a test document:
 * every text/select field gets its suggested value, and required image fields get a placeholder PNG.
 */
export function demoFields(template, { allFields = false } = {}) {
  const out = {};
  for (const f of template.fields ?? []) {
    if (f.input === "image") {
      if (f.required) out[f.name] = PLACEHOLDER_PNG;
      continue;
    }
    const v = suggestedValue(f);
    if (v !== "") out[f.name] = v;
    else if (f.required || allFields) out[f.name] = f.required ? "TEST" : "";
  }
  return out;
}

/**
 * Check values before generating, because every generate call is charged.
 * Returns a list of problems ([] = ok): missing required fields, unknown keys, bad select values, bad images.
 */
export function validateFields(template, values) {
  const problems = [];
  const byName = new Map((template.fields ?? []).map((f) => [f.name, f]));
  for (const f of byName.values()) {
    const v = values[f.name];
    const empty = v === undefined || v === null || String(v).trim() === "";
    if (f.required && empty) problems.push(`${f.name}: required (${f.label})`);
    if (empty) continue;
    if (f.input === "select" && f.options?.length && !f.options.some((o) => String(o.value) === String(v))) {
      problems.push(`${f.name}: must be one of ${f.options.map((o) => o.value).join(", ")}`);
    }
    if (f.input === "image" && !/^data:image\/(png|jpe?g);base64,/.test(String(v))) {
      problems.push(`${f.name}: must be a data URI (data:image/png;base64,...)`);
    }
  }
  for (const k of Object.keys(values)) if (!byName.has(k)) problems.push(`${k}: not a field of this template`);
  return problems;
}

/** Group fields by section, in the template's section order. */
export function fieldsBySection(template) {
  const sections = (template.sections ?? []).map((s) => ({ ...s, fields: [] }));
  const other = { id: "_other", title: "Other", fields: [] };
  for (const f of template.fields ?? []) {
    (sections.find((s) => s.id === f.section) ?? other).fields.push(f);
  }
  return [...sections, other].filter((s) => s.fields.length);
}
