// History is sampled by the native helper, even when this window is hidden.
let period = "7d",
  metric = "Size";
const units = { Size: "Pier size", CPU: "CPU", Packets: "Packets" };
const periods = { "1h": "hour", "1d": "day", "7d": "7 days", "30d": "30 days" };
function bytes(n) {
  if (!Number.isFinite(n)) return "Unavailable";
  if (n === 0) return "0 B";
  return Math.abs(n) >= 1e9
    ? (n / 1e9).toFixed(1) + " GB"
    : Math.abs(n) >= 1e6
    ? (n / 1e6).toFixed(1) + " MB"
    : (n / 1e3).toFixed(1) + " KB";
}
function value(n) {
  return metric === "Size"
    ? bytes(n)
    : metric === "CPU"
    ? n.toFixed(1) + "%"
    : n.toLocaleString();
}
function chart(points) {
  if (points.length < 2)
    return (
      '<div class="collect">' +
      (points.length
        ? "Collecting a second reading…"
        : "No readings for this period") +
      "</div>"
    );
  const min = Math.min(...points.map((p) => p[metric])),
    max = Math.max(...points.map((p) => p[metric]));
  const first = points[0].At,
    last = points.at(-1).At;
  const xy = points.map((p) => [
    50 + (244 * (p.At - first)) / Math.max(last - first, 1),
    max === min ? 50 : 88 - (76 * (p[metric] - min)) / (max - min),
  ]);
  const d = xy.map(([x, y]) => x.toFixed(2) + "," + y.toFixed(2)).join(" ");
  const duration = last - first;
  const label =
    duration >= 86400
      ? Math.round(duration / 86400) + "d"
      : duration >= 3600
      ? Math.round(duration / 3600) + "h"
      : Math.round(duration / 60) + "m";
  return `<svg viewBox="0 0 300 115" role="img" aria-label="${
    units[metric]
  } from ${value(points[0][metric])} to ${value(points.at(-1)[metric])}">
 <path d="M50 12H294M50 50H294M50 88H294" stroke="#0001"/>
 <path d="M50 88L${d}L294 88Z" fill="#469dfe22"/>
 <polyline points="${d}" fill="none" stroke="#287ffc" stroke-width="2" stroke-linejoin="round"/>
 <circle cx="294" cy="${xy.at(-1)[1]}" r="3.4" fill="#287ffc" stroke="white"/>
 <g font-size="10" fill="#626875"><text x="46" y="15" text-anchor="end">${tickLabel(
   max
 )}</text>
 ${
   max !== min
     ? '<text x="46" y="90" text-anchor="end">' + tickLabel(min) + "</text>"
     : ""
 }
 <text x="50" y="107">${label} span</text><text x="294" y="107" text-anchor="end">latest</text></g></svg>`;
}
function tickLabel(v) {
  if (metric === "Size") return +(v / 1e9).toFixed(2);
  return v.toLocaleString("en", {
    notation: "compact",
    maximumFractionDigits: 1,
  });
}
function renderStats() {
  const rows = state.Ships || [],
    sizes = rows.filter((s) => s.Size > 0).sort((a, b) => b.Size - a.Size);
  const history = state.Trends || {};
  const total = sizes.reduce((sum, s) => sum + s.Size, 0);
  let growth = 0,
    covered = 0;
  for (const s of sizes) {
    const points = (history[s.Name] || []).filter((p) => p.Size > 0);
    if (points.length > 1) {
      growth += points.at(-1).Size - points[0].Size;
      covered++;
    }
  }
  const filters = (dict, key, selectedKey) =>
    '<div class="segment">' +
    Object.entries(dict)
      .map(
        ([id, text]) =>
          `<button data-${key}="${id}" aria-pressed="${
            selectedKey === id
          }" class="${selectedKey === id ? "chosen" : ""}">${
            key === "period" ? id : text
          }</button>`
      )
      .join("") +
    "</div>";
  const cards = rows
    .map((s) => {
      const points = (history[s.Name] || []).filter((p) =>
        metric === "Size" ? p.Size > 0 : p[metric] >= 0
      );
      const currentValue =
        points.at(-1)?.[metric] ??
        (metric === "Size" && s.Size > 0 ? s.Size : null);
      const delta =
        points.length > 1 ? points.at(-1)[metric] - points[0][metric] : null;
      return `<section class="panel trend"><div class="row"><b class="grow truncate">${esc(
        s.Title
      )}</b><b>${currentValue == null ? "—" : value(currentValue)}</b></div>
    <small>${
      delta === null
        ? units[metric]
        : (delta > 0 ? "+" : "") + value(delta) + " over recorded period"
    }</small>${chart(points)}</section>`;
    })
    .join("");
  $("#workspace").innerHTML =
    pageTitle(
      "Statistics",
      "Pier size across your " +
        rows.length +
        (rows.length === 1 ? " ship" : " ships")
    ) +
    `<div class="usage"><section class="panel"><div class="row"><h3 class="grow">Disk usage</h3><small>Now</small></div>
 ${
   sizes
     .map(
       (s) =>
         `<div class="bar"><span class="truncate">${esc(
           s.Title
         )}</span><i><i style="width:${
           (100 * s.Size) / sizes[0].Size
         }%"></i></i><span>${bytes(s.Size)}</span></div>`
     )
     .join("") || '<p class="hint">Pier sizes are available for ships managed by Orraah.</p>'
 }</section>
 <section class="panel total"><b>On disk now</b><strong>${
   sizes.length ? bytes(total) : "—"
 }</strong>
 <small>${
   sizes.length
     ? "Largest pier · " + esc(sizes[0].Title) + " · " + bytes(sizes[0].Size)
     : "No pier sizes reported"
 }</small>
 <div class="grow"></div><small>Growth · past ${periods[period]}</small><h2>${
      covered === sizes.length && covered
        ? (growth > 0 ? "+" : "") + bytes(growth)
        : "Collecting history"
    }</h2></section></div>
 <div class="trends row"><h3>Trends</h3>${filters(
   units,
   "metric",
   metric
 )}${filters(periods, "period", period)}</div>
 <div class="charts">${cards}</div>
 <p class="hint">Sampled on this Mac about once a minute while Crusal runs. Charts show available readings up to the selected range. ${
   metric === "Packets"
     ? "Packets are cumulative incoming and outgoing process counters and can reset."
     : metric === "CPU"
     ? "CPU includes Vere’s worker processes and can exceed 100%."
     : "Pier sizes come from Orraah. Chart scales use GB."
 }</p>`;
}
let reports = new Map(),
  pendingInspection = null;
function inspectShip(desk = "") {
  const s = current();
  if (!s?.Port || pendingInspection) return;
  pendingInspection = { name: selected, desk };
  window.webkit.messageHandlers.crusal.postMessage({
    Action: "inspect",
    Name: selected,
    Desk: desk,
  });
}
function parseVats(text) {
  const desks = [];
  for (const block of (text || "").split(/^::\s*$/m)) {
    const lines = block.trim().split("\n"),
      id = lines.shift()?.trim();
    if (!/^%[a-z][a-z0-9-]*$/.test(id)) continue;
    const fields = {};
    for (const line of lines) {
      const index = line.indexOf(":");
      if (index > 0)
        fields[line.slice(0, index).trim()] = line.slice(index + 1).trim();
    }
    if (!fields["app status"]) continue;
    desks.push({ id: id.slice(1), fields, output: block.trim() });
  }
  return desks;
}
function receiveReport(data) {
  pendingInspection = null;
  let r = reports.get(data.Name);
  if (!data.Desk || !r) {
    r = { ...data, apps: parseVats(data.Output) };
    r.picked = r.apps[0]?.id;
  } else {
    r.Problem = data.Problem;
    const app = parseVats(data.Output).find((d) => d.id === data.Desk);
    if (app) {
      r.apps = r.apps.map((d) => (d.id === data.Desk ? app : d));
      r.picked = data.Desk;
    }
  }
  reports.set(data.Name, r);
  if (advanced && current()) {
    if (data.Name !== selected && !reports.has(selected)) inspectShip();
    renderAdvanced();
  }
}
const deskNames = {
  base: "Arvo base",
  webterm: "Terminal",
  landscape: "Landscape",
  pet: "Realm Pet",
};
function shipType(name) {
  if (name.includes("--")) return "Comet";
  return name.split("-").length > 2
    ? "Moon"
    : name.includes("-")
    ? "Planet"
    : name.length === 6
    ? "Star"
    : name.length === 3
    ? "Galaxy"
    : "Unknown";
}
function renderAdvanced() {
  const s = current(),
    r = reports.get(selected) || {},
    apps = r.apps || [];
  const picked = apps.find((d) => d.id === r.picked);
  const count = apps.filter((d) => d.fields["app status"] === "running").length;
  const info = (k, v) =>
    `<div><small>${k}</small><div>${esc(v || "—")}</div></div>`;
  const fields = [
    ["Ship type", shipType(s.Name)],
    ["Parent / sponsor", r.Parent],
    ["Life · rift", r.Life && r.Life + " · " + r.Rift],
    [
      "Kelvin",
      apps.find((d) => d.id === "base")?.fields["/sys/kelvin"] || s.Kelvin,
    ],
    ["Runtime", s.Runtime && "vere " + s.Runtime],
    ["Event at replay", r.Event && Number(r.Event).toLocaleString()],
    [
      "Loom",
      r.Loom
        ? Number(r.Loom) / 1024 + " GB"
        : s.Loom && Number(s.Loom) >= 30 && Number(s.Loom) <= 40
        ? 2 ** (Number(s.Loom) - 30) + " GB"
        : "",
    ],
    ["Pier size", s.Size > 0 && bytes(s.Size)],
    ["Ames port", r.Ames && "UDP " + r.Ames],
    ["HTTP port", s.Port && "localhost:" + s.Port],
    ["Uptime", r.Uptime],
    ["Pier folder", s.Folder && "…/" + s.Folder],
  ];
  const table = apps
    .map(({ id, fields: f }, i) => {
      const hash = f["%cz hash"] || f["%cz hash ends in"] || "";
      const pending = f["pending updates"] && f["pending updates"] !== "~";
      const title = deskNames[id] || id[0].toUpperCase() + id.slice(1);
      const status =
        f["app status"] === "running"
          ? pending
            ? "Update pending"
            : "Running"
          : "Suspended";
      return `<tr class="${
        picked?.id === id ? "picked" : ""
      }"><td><div class="row"><i style="background:${
        colors[i % colors.length]
      }">${esc(title[0])}</i><span><b>${esc(title)}</b><small>%${esc(
        id
      )}</small></span></div></td>
    <td><small class="pill ${
      status === "Running" ? "running" : pending ? "pending" : ""
    }">${status}</small></td>
    <td>${esc(f["source ship"] || "—")}</td><td title="${esc(hash)}">${esc(
        hash.length > 15 ? hash.slice(0, 7) + "…" + hash.slice(-5) : hash || "—"
      )}</td>
    <td><button data-desk="${esc(id)}" ${
        pendingInspection || !s.Port ? "disabled" : ""
      }>+vats</button></td></tr>`;
    })
    .join("");
  const rail = ships
    .filter((v) => tab === "ships" || state.Config.Domains[v.Name])
    .map(
      (v) =>
        `<button data-switch="${esc(v.Name)}" aria-label="~${esc(
          v.Name
        )}" title="~${esc(v.Name)}" aria-pressed="${v === s}">${mark(
          v
        )}</button>`
    )
    .join("");
  const route = domain(),
    active = !!state.Enabled[route];
  $("#workspace").innerHTML = `<div class="wide"><div class="rail">${button(
    "overview",
    "»",
    "secondary"
  )}${rail}</div><div class="advanced">
 <div class="row identity">${mark(s, true)}<div class="grow"><h2>${esc(
    s.Title
  )}</h2><div class="muted">~${esc(s.Name)}</div>
 <div class="meta">${status(s)} ${s.Size ? "· " + bytes(s.Size) : ""} ${
    s.Runtime ? "· runtime " + esc(s.Runtime) : ""
  }</div></div>${button("overview", "", "secondary", "close")}</div>
 <div class="tabs">${button("overview", "Overview", "")}${button(
    "advanced",
    "»  Advanced",
    "on"
  )}</div>
 ${heading(
   "Ship",
   s.Port
     ? button(
         "inspect",
         pendingInspection ? "Reading…" : "Refresh",
         "link",
         "refresh"
       )
     : ""
 )}
 <div class="facts panel">${fields.map(([k, v]) => info(k, v)).join("")}</div>
 ${
   r.Problem || !s.Port
     ? '<p class="hint">' + esc(r.Problem || s.Issue) + "</p>"
     : ""
 }
 <div class="desk-layout"><div>${heading(
   "Apps <span>" + apps.length + " desks · " + count + " running</span>"
 )}
 <div class="panel desks">${
   apps.length
     ? `<table><thead><tr><th>App</th><th>Status</th><th>Source</th><th>Desk hash</th><th>Run</th></tr></thead><tbody>${table}</tbody></table>`
     : '<p class="hint">' +
       (pendingInspection
         ? "Reading +vats…"
         : "No desk information available.") +
       "</p>"
 }</div></div>
 <div>${heading(
   "Output"
 )}<div class="terminal"><div class="row"><code class="grow">+vats ${
    picked ? "%" + esc(picked.id) : ""
  }</code>${picked ? button("copyOutput", "Copy", "") : ""}</div>
 <pre id="vatOutput">${esc(
   picked?.output || "Select a desk to view its details."
 )}</pre>
 ${
   picked?.fields["%cz hash"]
     ? `<small>Desk hash</small><code>${esc(picked.fields["%cz hash"])}</code>`
     : ""
 }</div></div></div>
 ${heading("Local routing", button("connection", "Configure", "link"))}
 <div class="facts panel">${info("Route", route || "Unassigned")}${info(
    "Access",
    active ? "Enabled" : "Local only"
  )}${info(
    label(),
    active
      ? gateway()
        ? "10.88.0.2:8443"
        : connection().IP + ":8443"
      : "Off for this ship"
  )}${info(
    "Certificate",
    state.Expiry[route]
      ? new Date(state.Expiry[route] * 1000).toLocaleDateString()
      : "No expiry recorded"
  )}</div>
 </div></div>`;
}
function handleInsights(el) {
  const d = el.dataset;
  if (d.metric) {
    metric = d.metric;
    renderStats();
  } else if (d.period) {
    if (!busy) {
      period = d.period;
      send("statistics", { Domain: period });
    }
  } else if (d.switch) {
    selected = d.switch;
    inspectShip();
    renderAdvanced();
  } else if (d.desk || d.action === "inspect") {
    inspectShip(d.desk);
    renderAdvanced();
  } else if (d.action === "copyOutput") {
    native("copy", $("#vatOutput").textContent);
    el.textContent = "Copied";
  } else return false;
  return true;
}
