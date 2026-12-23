package api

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
      --border: #262c3a;
      --text: #e6eaf2;
      --muted: #9aa4b8;
      --accent: #3b82f6;
      --get: #22c55e;
      --post: #3b82f6;
      --put: #f59e0b;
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
    .actions { display: flex; gap: 0.75rem; align-items: center; }
    .btn {
      display: inline-block;
      padding: 0.45rem 0.85rem;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: var(--bg);
      color: var(--text);
      text-decoration: none;
      font-size: 0.85rem;
      cursor: pointer;
    }
    .btn:hover { border-color: var(--accent); }
    main { max-width: 1100px; margin: 0 auto; padding: 1.5rem; }
    .toolbar { display: flex; gap: 0.75rem; margin-bottom: 1rem; flex-wrap: wrap; }
    input[type="search"] {
      flex: 1;
      min-width: 240px;
      padding: 0.55rem 0.8rem;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: var(--surface);
      color: var(--text);
      font-size: 0.9rem;
    }
    .endpoint {
      display: flex;
      align-items: baseline;
      gap: 0.75rem;
      padding: 0.65rem 0.9rem;
      border: 1px solid var(--border);
      border-radius: 8px;
      background: var(--surface);
      margin-bottom: 0.5rem;
    }
    .method {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 0.75rem;
      font-weight: 700;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
      text-transform: uppercase;
      min-width: 60px;
      text-align: center;
      color: #0b0e14;
    }
    .method.get { background: var(--get); }
    .method.post { background: var(--post); color: #fff; }
    .method.put { background: var(--put); }
    .method.delete { background: var(--delete); color: #fff; }
    .path { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.9rem; }
    .summary { color: var(--muted); font-size: 0.85rem; margin-left: auto; }
    pre {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 1rem;
      overflow-x: auto;
      font-size: 0.82rem;
      display: none;
    }
    .meta { color: var(--muted); font-size: 0.85rem; margin-bottom: 1rem; }
  </style>
</head>
<body>
  <header>
    <div>
      <h1>NaviServer v3 API Reference</h1>
      <p>OpenAPI 3.1 specification served directly from the daemon</p>
    </div>
    <div class="actions">
      <a class="btn" href="/api/openapi.yaml" target="_blank" rel="noopener">Download openapi.yaml</a>
      <button class="btn" id="toggleRaw" type="button">Show Raw YAML</button>
    </div>
  </header>
  <main>
    <div class="toolbar">
      <input id="filter" type="search" placeholder="Filter endpoints by path, method, or summary..." />
    </div>
    <div class="meta" id="meta">Loading /api/openapi.yaml...</div>
    <div id="endpoints"></div>
    <pre id="rawSpec"></pre>
  </main>
  <script>
    (async function () {
      const metaEl = document.getElementById("meta");
      const listEl = document.getElementById("endpoints");
      const rawEl = document.getElementById("rawSpec");
      const filterEl = document.getElementById("filter");
      const toggleBtn = document.getElementById("toggleRaw");
      let showingRaw = false;

      toggleBtn.addEventListener("click", () => {
        showingRaw = !showingRaw;
        rawEl.style.display = showingRaw ? "block" : "none";
        listEl.style.display = showingRaw ? "none" : "block";
        toggleBtn.textContent = showingRaw ? "Show Endpoints" : "Show Raw YAML";
      });

      try {
        const res = await fetch("/api/openapi.yaml");
        if (!res.ok) throw new Error("HTTP " + res.status);
        const yamlText = await res.text();
        rawEl.textContent = yamlText;

        const lines = yamlText.split(/\r?\n/);
        const endpoints = [];
        let inPaths = false;
        let currentPath = "";
        let currentMethod = "";

        for (const line of lines) {
          if (/^paths:\s*$/.test(line)) { inPaths = true; continue; }
          if (inPaths && /^[a-zA-Z0-9_-]+:/.test(line)) { inPaths = false; continue; }
          if (!inPaths) continue;

          const pathMatch = line.match(/^  (\/[^:]*):\s*$/);
          if (pathMatch) {
            currentPath = pathMatch[1];
            currentMethod = "";
            continue;
          }
          const methodMatch = line.match(/^    (get|post|put|delete|patch):\s*$/i);
          if (methodMatch && currentPath) {
            currentMethod = methodMatch[1].toLowerCase();
            endpoints.push({ method: currentMethod, path: currentPath, summary: "" });
            continue;
          }
          const summaryMatch = line.match(/^      summary:\s*(.+)$/);
          if (summaryMatch && endpoints.length > 0 && currentMethod) {
            endpoints[endpoints.length - 1].summary = summaryMatch[1].trim().replace(/^["']|["']$/g, "");
          }
        }

        const render = () => {
          const q = filterEl.value.trim().toLowerCase();
          const filtered = endpoints.filter(e =>
            !q || e.path.toLowerCase().includes(q) || e.method.includes(q) || e.summary.toLowerCase().includes(q)
          );
          metaEl.textContent = "Showing " + filtered.length + " of " + endpoints.length + " operations from /api/openapi.yaml";
          listEl.innerHTML = "";
          for (const ep of filtered) {
            const row = document.createElement("div");
            row.className = "endpoint";
            row.innerHTML =
              '<span class="method ' + ep.method + '">' + ep.method + '</span>' +
              '<span class="path"></span>' +
              '<span class="summary"></span>';
            row.querySelector(".path").textContent = ep.path;
            row.querySelector(".summary").textContent = ep.summary;
            listEl.appendChild(row);
          }
        };

        filterEl.addEventListener("input", render);
        render();
      } catch (err) {
        metaEl.textContent = "Failed to load /api/openapi.yaml: " + err.message;
      }
    })();
  </script>
</body>
</html>
`
