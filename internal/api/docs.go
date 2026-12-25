package api

import (
	"encoding/json"
	"sync"

	openapispec "naviserver/api"

	"gopkg.in/yaml.v3"
)

var (
	openAPIJSONOnce  sync.Once
	openAPIJSONBytes []byte
	openAPIJSONErr   error
)

func getOpenAPISpecJSON() ([]byte, error) {
	openAPIJSONOnce.Do(func() {
		var parsed any
		if err := yaml.Unmarshal(openapispec.OpenAPISpec, &parsed); err != nil {
			openAPIJSONErr = err
			return
		}
		openAPIJSONBytes, openAPIJSONErr = json.Marshal(parsed)
	})
	return openAPIJSONBytes, openAPIJSONErr
}

const openAPIDocsHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>NaviServer v3 API Reference</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #0f1117;
      --surface: #171b24;
      --elevated: #1e2430;
      --border: #262c3a;
      --text: #e6eaf2;
      --muted: #9aa4b8;
      --accent: #6366f1;
      --get: #22c55e;
      --post: #3b82f6;
      --put: #f59e0b;
      --patch: #a855f7;
      --delete: #ef4444;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.5;
    }
    header {
      padding: 1.25rem 1.5rem;
      border-bottom: 1px solid var(--border);
      background: var(--surface);
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 1rem;
    }
    header h1 { margin: 0; font-size: 1.25rem; }
    header p { margin: 0.25rem 0 0; color: var(--muted); font-size: 0.9rem; }
    .actions { display: flex; gap: 0.6rem; align-items: center; flex-wrap: wrap; }
    .btn {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      padding: 0.45rem 0.85rem;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: var(--bg);
      color: var(--text);
      text-decoration: none;
      font-size: 0.82rem;
      cursor: pointer;
    }
    .btn:hover { border-color: var(--accent); }
    .btn-sm { padding: 0.25rem 0.6rem; font-size: 0.75rem; }
    main { max-width: 1120px; margin: 0 auto; padding: 1.5rem; }
    .toolbar { display: flex; gap: 0.75rem; margin-bottom: 0.85rem; flex-wrap: wrap; }
    input[type="search"] {
      flex: 1;
      min-width: 240px;
      padding: 0.55rem 0.8rem;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: var(--surface);
      color: var(--text);
      font-size: 0.9rem;
      outline: none;
    }
    input[type="search"]:focus { border-color: var(--accent); }
    .tags { display: flex; flex-wrap: wrap; gap: 0.4rem; margin-bottom: 1rem; }
    .tag-pill {
      padding: 0.25rem 0.65rem;
      border-radius: 999px;
      border: 1px solid var(--border);
      background: var(--surface);
      color: var(--muted);
      font-size: 0.78rem;
      cursor: pointer;
    }
    .tag-pill.active, .tag-pill:hover {
      border-color: var(--accent);
      color: var(--text);
      background: rgba(99, 102, 241, 0.16);
    }
    .meta { color: var(--muted); font-size: 0.85rem; margin-bottom: 1rem; }
    details.endpoint {
      border: 1px solid var(--border);
      border-radius: 10px;
      background: var(--surface);
      margin-bottom: 0.6rem;
      overflow: hidden;
    }
    details.endpoint[open] { border-color: rgba(99, 102, 241, 0.45); }
    summary.endpoint-head {
      list-style: none;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.75rem;
      padding: 0.7rem 0.95rem;
      cursor: pointer;
      user-select: none;
    }
    summary.endpoint-head::-webkit-details-marker { display: none; }
    summary.endpoint-head:hover { background: rgba(255, 255, 255, 0.025); }
    .chev {
      color: var(--muted);
      font-size: 0.75rem;
      transition: transform 0.15s ease;
      width: 14px;
      text-align: center;
    }
    details.endpoint[open] .chev { transform: rotate(90deg); }
    .method {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 0.72rem;
      font-weight: 700;
      padding: 0.18rem 0.5rem;
      border-radius: 5px;
      text-transform: uppercase;
      min-width: 62px;
      text-align: center;
      color: #0b0e14;
    }
    .method.get { background: var(--get); }
    .method.post { background: var(--post); color: #fff; }
    .method.put { background: var(--put); }
    .method.patch { background: var(--patch); color: #fff; }
    .method.delete { background: var(--delete); color: #fff; }
    .path { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.88rem; font-weight: 600; word-break: break-all; }
    .summary { color: var(--muted); font-size: 0.84rem; margin-left: auto; }
    .endpoint-body {
      border-top: 1px solid var(--border);
      padding: 1rem 1.1rem;
      background: #121620;
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }
    .badges { display: flex; flex-wrap: wrap; gap: 0.4rem; }
    .badge {
      font-size: 0.72rem;
      padding: 0.15rem 0.5rem;
      border-radius: 999px;
      border: 1px solid var(--border);
      background: var(--elevated);
      color: var(--muted);
    }
    .badge.auth { border-color: rgba(245, 158, 11, 0.35); color: #fcd34d; background: rgba(245, 158, 11, 0.1); }
    .badge.public { border-color: rgba(34, 197, 94, 0.35); color: #86efac; background: rgba(34, 197, 94, 0.1); }
    .desc { margin: 0; font-size: 0.86rem; color: var(--muted); }
    .section-title {
      margin: 0 0 0.5rem;
      font-size: 0.78rem;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--muted);
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 0.5rem;
    }
    table.schema-table {
      width: 100%;
      border-collapse: collapse;
      font-size: 0.82rem;
      border: 1px solid var(--border);
      border-radius: 8px;
      overflow: hidden;
      background: var(--surface);
    }
    table.schema-table th, table.schema-table td {
      text-align: left;
      padding: 0.45rem 0.65rem;
      border-bottom: 1px solid var(--border);
      vertical-align: top;
    }
    table.schema-table th {
      color: var(--muted);
      font-weight: 600;
      font-size: 0.75rem;
      background: var(--elevated);
    }
    table.schema-table tr:last-child td { border-bottom: 0; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
    .req { color: #f87171; font-size: 0.72rem; font-weight: 600; margin-left: 0.25rem; }
    .code-box {
      position: relative;
      background: var(--bg);
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 0.75rem 0.9rem;
      overflow-x: auto;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 0.8rem;
      line-height: 1.45;
      margin: 0.45rem 0 0;
      color: #dbeafe;
    }
    .response-card {
      border: 1px solid var(--border);
      border-radius: 8px;
      background: var(--surface);
      padding: 0.65rem 0.85rem;
      margin-bottom: 0.55rem;
    }
    .response-card:last-child { margin-bottom: 0; }
    .response-head { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
    .status-code {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 0.76rem;
      font-weight: 700;
      padding: 0.12rem 0.45rem;
      border-radius: 4px;
      background: rgba(34, 197, 94, 0.16);
      color: #86efac;
      border: 1px solid rgba(34, 197, 94, 0.35);
    }
    .status-code.s4xx { background: rgba(245, 158, 11, 0.16); color: #fcd34d; border-color: rgba(245, 158, 11, 0.35); }
    .status-code.s5xx { background: rgba(239, 68, 68, 0.16); color: #fca5a5; border-color: rgba(239, 68, 68, 0.35); }
    pre#rawSpec {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 1rem;
      overflow-x: auto;
      font-size: 0.82rem;
      display: none;
    }
    @media (max-width: 640px) {
      main { padding: 1rem; }
      .summary { margin-left: 0; width: 100%; }
    }
  </style>
</head>
<body>
  <header>
    <div>
      <h1>NaviServer v3 API Reference</h1>
      <p>Interactive OpenAPI 3.1 reference served directly from the daemon</p>
    </div>
    <div class="actions">
      <a class="btn" href="/api/openapi.yaml" target="_blank" rel="noopener">Download openapi.yaml</a>
      <a class="btn" href="/api/openapi.json" target="_blank" rel="noopener">OpenAPI JSON</a>
      <button class="btn" id="toggleRaw" type="button">Show Raw YAML</button>
    </div>
  </header>
  <main>
    <div class="toolbar">
      <input id="filter" type="search" placeholder="Filter endpoints by path, method, tag, or summary..." />
    </div>
    <div class="tags" id="tags"></div>
    <div class="meta" id="meta">Loading /api/openapi.json...</div>
    <div id="endpoints"></div>
    <pre id="rawSpec"></pre>
  </main>
  <script>
    (async function () {
      const metaEl = document.getElementById("meta");
      const listEl = document.getElementById("endpoints");
      const tagsEl = document.getElementById("tags");
      const rawEl = document.getElementById("rawSpec");
      const filterEl = document.getElementById("filter");
      const toggleBtn = document.getElementById("toggleRaw");
      let showingRaw = false;
      let rawLoaded = false;
      let activeTag = "";

      toggleBtn.addEventListener("click", async () => {
        showingRaw = !showingRaw;
        if (showingRaw && !rawLoaded) {
          try {
            const res = await fetch("/api/openapi.yaml");
            rawEl.textContent = await res.text();
            rawLoaded = true;
          } catch (err) {
            rawEl.textContent = "Failed to load /api/openapi.yaml: " + err.message;
          }
        }
        rawEl.style.display = showingRaw ? "block" : "none";
        listEl.style.display = showingRaw ? "none" : "block";
        tagsEl.style.display = showingRaw ? "none" : "flex";
        toggleBtn.textContent = showingRaw ? "Show Endpoints" : "Show Raw YAML";
      });

      const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

      const resolveRef = (spec, ref, seen) => {
        if (!ref || !ref.startsWith("#/")) return null;
        if (seen.has(ref)) return { type: "object", description: "(recursive ref " + ref + ")" };
        const parts = ref.slice(2).split("/");
        let cur = spec;
        for (const p of parts) {
          if (cur && typeof cur === "object" && p in cur) cur = cur[p];
          else return null;
        }
        return cur;
      };

      const deref = (spec, schema, seen = new Set()) => {
        if (!schema || typeof schema !== "object") return null;
        if (schema.$ref) {
          const nextSeen = new Set(seen);
          const resolved = resolveRef(spec, schema.$ref, seen);
          nextSeen.add(schema.$ref);
          return resolved ? deref(spec, resolved, nextSeen) : { type: schema.$ref.split("/").pop() };
        }
        return schema;
      };

      const schemaTypeLabel = (spec, rawSchema, depth = 0) => {
        if (!rawSchema) return "any";
        if (rawSchema.$ref) return rawSchema.$ref.split("/").pop();
        const s = rawSchema;
        if (s.enum) return (Array.isArray(s.type) ? s.type.join(" | ") : (s.type || "string")) + " (" + s.enum.join(" | ") + ")";
        const t = Array.isArray(s.type) ? s.type.join(" | ") : s.type;
        if (t === "array" && s.items) {
          return schemaTypeLabel(spec, s.items, depth + 1) + "[]";
        }
        if (s.format) return (t || "string") + " (" + s.format + ")";
        if (s.oneOf) return s.oneOf.map((x) => schemaTypeLabel(spec, x, depth + 1)).join(" | ");
        if (s.anyOf) return s.anyOf.map((x) => schemaTypeLabel(spec, x, depth + 1)).join(" | ");
        return t || (s.properties ? "object" : "any");
      };

      const sampleValue = (spec, rawSchema, seen = new Set(), depth = 0) => {
        if (!rawSchema || depth > 5) return {};
        if (rawSchema.example !== undefined) return rawSchema.example;
        if (rawSchema.default !== undefined) return rawSchema.default;
        let s = rawSchema;
        let nextSeen = seen;
        if (rawSchema.$ref) {
          if (seen.has(rawSchema.$ref)) return {};
          nextSeen = new Set(seen);
          nextSeen.add(rawSchema.$ref);
          s = resolveRef(spec, rawSchema.$ref, seen);
          if (!s) return {};
        }
        if (Array.isArray(s.enum) && s.enum.length > 0) return s.enum[0];
        if (s.oneOf && s.oneOf.length) return sampleValue(spec, s.oneOf[0], nextSeen, depth + 1);
        if (s.anyOf && s.anyOf.length) return sampleValue(spec, s.anyOf[0], nextSeen, depth + 1);
        const rawType = Array.isArray(s.type) ? (s.type.find((x) => x !== "null") || "string") : s.type;
        if (rawType === "object" || s.properties) {
          const obj = {};
          const props = s.properties || {};
          for (const [k, v] of Object.entries(props)) {
            obj[k] = sampleValue(spec, v, nextSeen, depth + 1);
          }
          if (Object.keys(obj).length === 0 && s.additionalProperties && typeof s.additionalProperties === "object") {
            obj["key"] = sampleValue(spec, s.additionalProperties, nextSeen, depth + 1);
          }
          return obj;
        }
        if (rawType === "array") {
          return s.items ? [sampleValue(spec, s.items, nextSeen, depth + 1)] : [];
        }
        if (rawType === "integer") return 0;
        if (rawType === "number") return 0;
        if (rawType === "boolean") return true;
        if (s.format === "date-time") return "2026-01-01T00:00:00Z";
        if (s.format === "uri") return "https://example.com";
        if (s.format === "binary") return "<binary>";
        return "string";
      };

      const renderSchemaTable = (spec, rawSchema) => {
        const s = deref(spec, rawSchema);
        if (!s) return "";
        if ((s.type === "array" || (Array.isArray(s.type) && s.type.includes("array"))) && s.items) {
          const itemSchema = deref(spec, s.items);
          if (itemSchema && itemSchema.properties) {
            return '<div style="font-size:0.78rem;color:var(--muted);margin-bottom:0.35rem;">Array of <span class="mono">' + esc(schemaTypeLabel(spec, s.items)) + '</span>:</div>' + renderSchemaTable(spec, itemSchema);
          }
          return "";
        }
        if (!s.properties || Object.keys(s.properties).length === 0) return "";
        const reqSet = new Set(Array.isArray(s.required) ? s.required : []);
        let html = '<table class="schema-table"><thead><tr><th>Field</th><th>Type</th><th>Description</th></tr></thead><tbody>';
        for (const [field, prop] of Object.entries(s.properties)) {
          const resolvedProp = deref(spec, prop) || prop;
          const descParts = [];
          if (resolvedProp && resolvedProp.description) descParts.push(resolvedProp.description);
          if (resolvedProp && resolvedProp.default !== undefined) descParts.push("Default: " + JSON.stringify(resolvedProp.default));
          html += '<tr>' +
            '<td class="mono">' + esc(field) + (reqSet.has(field) ? '<span class="req">*</span>' : '') + '</td>' +
            '<td class="mono" style="color:#93c5fd;">' + esc(schemaTypeLabel(spec, prop)) + '</td>' +
            '<td style="color:var(--muted);">' + esc(descParts.join(" · ")) + '</td>' +
            '</tr>';
        }
        html += '</tbody></table>';
        return html;
      };

      const renderMediaContent = (spec, contentMap, copyLabel) => {
        if (!contentMap || typeof contentMap !== "object") return "";
        let html = "";
        for (const [mediaType, mediaObj] of Object.entries(contentMap)) {
          const schema = mediaObj && mediaObj.schema;
          html += '<div style="margin-top:0.35rem;">';
          html += '<div style="font-size:0.76rem;color:var(--muted);margin-bottom:0.35rem;" class="mono">' + esc(mediaType) + '</div>';
          if (schema) {
            html += renderSchemaTable(spec, schema);
            if (mediaType.includes("json")) {
              const exampleObj = mediaObj.example !== undefined ? mediaObj.example : sampleValue(spec, schema);
              const pretty = JSON.stringify(exampleObj, null, 2);
              html += '<div style="display:flex;justify-content:space-between;align-items:center;margin-top:0.45rem;">' +
                '<span style="font-size:0.74rem;color:var(--muted);">' + esc(copyLabel) + '</span>' +
                '<button type="button" class="btn btn-sm copy-json" data-json="' + esc(pretty) + '">Copy JSON</button>' +
                '</div>' +
                '<pre class="code-box">' + esc(pretty) + '</pre>';
            }
          }
          html += '</div>';
        }
        return html;
      };

      try {
        const res = await fetch("/api/openapi.json");
        if (!res.ok) throw new Error("HTTP " + res.status);
        const spec = await res.json();

        const endpoints = [];
        const tagSet = new Set();
        const methodsOrder = ["get", "post", "put", "patch", "delete"];
        for (const [path, pathItem] of Object.entries(spec.paths || {})) {
          if (!pathItem || typeof pathItem !== "object") continue;
          const sharedParams = Array.isArray(pathItem.parameters) ? pathItem.parameters : [];
          for (const method of methodsOrder) {
            const op = pathItem[method];
            if (!op || typeof op !== "object") continue;
            const tags = Array.isArray(op.tags) ? op.tags : [];
            tags.forEach((t) => tagSet.add(t));
            const opParams = Array.isArray(op.parameters) ? op.parameters : [];
            endpoints.push({
              method,
              path,
              summary: op.summary || "",
              description: op.description || "",
              tags,
              security: op.security,
              parameters: [...sharedParams, ...opParams],
              requestBody: op.requestBody || null,
              responses: op.responses || {},
            });
          }
        }

        const renderTags = () => {
          tagsEl.innerHTML = "";
          const allBtn = document.createElement("button");
          allBtn.type = "button";
          allBtn.className = "tag-pill" + (activeTag === "" ? " active" : "");
          allBtn.textContent = "All (" + endpoints.length + ")";
          allBtn.addEventListener("click", () => { activeTag = ""; renderTags(); render(); });
          tagsEl.appendChild(allBtn);
          for (const tag of Array.from(tagSet)) {
            const count = endpoints.filter((e) => e.tags.includes(tag)).length;
            const btn = document.createElement("button");
            btn.type = "button";
            btn.className = "tag-pill" + (activeTag === tag ? " active" : "");
            btn.textContent = tag + " (" + count + ")";
            btn.addEventListener("click", () => { activeTag = activeTag === tag ? "" : tag; renderTags(); render(); });
            tagsEl.appendChild(btn);
          }
        };

        const render = () => {
          const q = filterEl.value.trim().toLowerCase();
          const filtered = endpoints.filter((e) => {
            if (activeTag && !e.tags.includes(activeTag)) return false;
            if (!q) return true;
            return (
              e.path.toLowerCase().includes(q) ||
              e.method.includes(q) ||
              e.summary.toLowerCase().includes(q) ||
              e.description.toLowerCase().includes(q) ||
              e.tags.some((t) => t.toLowerCase().includes(q))
            );
          });
          metaEl.textContent = "Showing " + filtered.length + " of " + endpoints.length + " operations from /api/openapi.yaml (click any endpoint to inspect request & response schemas)";
          listEl.innerHTML = "";

          for (const ep of filtered) {
            const details = document.createElement("details");
            details.className = "endpoint";

            const isPublic = Array.isArray(ep.security) && ep.security.length === 0;
            const authBadge = isPublic
              ? '<span class="badge public">Public</span>'
              : '<span class="badge auth">Authenticated</span>';
            const tagBadges = ep.tags.map((t) => '<span class="badge">' + esc(t) + '</span>').join("");

            let bodyHtml = '<div class="badges">' + authBadge + tagBadges + '</div>';
            if (ep.description) {
              bodyHtml += '<p class="desc">' + esc(ep.description) + '</p>';
            }

            if (ep.parameters.length > 0) {
              bodyHtml += '<div><h4 class="section-title">Parameters</h4>';
              bodyHtml += '<table class="schema-table"><thead><tr><th>Name</th><th>In</th><th>Type</th><th>Description</th></tr></thead><tbody>';
              for (const rawParam of ep.parameters) {
                const p = deref(spec, rawParam) || rawParam;
                bodyHtml += '<tr>' +
                  '<td class="mono">' + esc(p.name) + (p.required ? '<span class="req">*</span>' : '') + '</td>' +
                  '<td class="mono">' + esc(p.in) + '</td>' +
                  '<td class="mono" style="color:#93c5fd;">' + esc(schemaTypeLabel(spec, p.schema)) + '</td>' +
                  '<td style="color:var(--muted);">' + esc(p.description || "") + '</td>' +
                  '</tr>';
              }
              bodyHtml += '</tbody></table></div>';
            }

            if (ep.requestBody) {
              const rb = deref(spec, ep.requestBody) || ep.requestBody;
              bodyHtml += '<div><h4 class="section-title">Request Body' + (rb.required ? ' <span class="req">required</span>' : '') + '</h4>';
              if (rb.description) bodyHtml += '<p class="desc">' + esc(rb.description) + '</p>';
              bodyHtml += renderMediaContent(spec, rb.content, "Example JSON Request Body");
              bodyHtml += '</div>';
            }

            const respEntries = Object.entries(ep.responses || {});
            if (respEntries.length > 0) {
              bodyHtml += '<div><h4 class="section-title">Responses</h4>';
              for (const [code, rawResp] of respEntries) {
                const r = deref(spec, rawResp) || rawResp;
                const cls = code.startsWith("5") ? "s5xx" : code.startsWith("4") ? "s4xx" : "";
                bodyHtml += '<div class="response-card"><div class="response-head">' +
                  '<span class="status-code ' + cls + '">' + esc(code) + '</span>' +
                  '<span style="font-size:0.84rem;">' + esc((r && r.description) || "") + '</span>' +
                  '</div>' +
                  renderMediaContent(spec, r && r.content, "Example JSON Response") +
                  '</div>';
              }
              bodyHtml += '</div>';
            }

            details.innerHTML =
              '<summary class="endpoint-head">' +
                '<span class="chev">&#9654;</span>' +
                '<span class="method ' + ep.method + '">' + ep.method + '</span>' +
                '<span class="path">' + esc(ep.path) + '</span>' +
                '<span class="summary">' + esc(ep.summary) + '</span>' +
              '</summary>' +
              '<div class="endpoint-body">' + bodyHtml + '</div>';

            listEl.appendChild(details);
          }

          listEl.querySelectorAll(".copy-json").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const text = btn.getAttribute("data-json") || "";
              try {
                await navigator.clipboard.writeText(text);
                const prev = btn.textContent;
                btn.textContent = "Copied!";
                setTimeout(() => { btn.textContent = prev; }, 1200);
              } catch (_) {}
            });
          });
        };

        filterEl.addEventListener("input", render);
        renderTags();
        render();
      } catch (err) {
        metaEl.textContent = "Failed to load /api/openapi.json: " + err.message;
      }
    })();
  </script>
</body>
</html>
`
