const $ = (s) => document.querySelector(s);
const icons = {
  list: "M4 6h.1M4 12h.1M4 18h.1M9 6h11M9 12h11M9 18h11",
  tiles: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  table: "M3 4h18v16H3zM3 10h18M3 15h18M10 4v16",
  gear: "M10 2h4l1 3 3-1 3 4-2 2v4l2 2-3 4-3-1-1 3h-4l-1-3-3 1-3-4 2-2v-4L3 8l3-4 3 1zM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0",
  server: "M3 4h18v6H3zM3 14h18v6H3zM7 7h.1M7 17h.1",
  globe:
    "M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M2 12h20M12 2c-6 5-6 15 0 20 6-5 6-15 0-20",
  route:
    "M8 6a3 3 0 1 1-6 0 3 3 0 0 1 6 0M22 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0M8 6h9a3 3 0 0 1 0 6H7a3 3 0 0 0 0 6h9",
  help: "M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M9 9a3 3 0 1 1 4 3q-1 .3-1 2M12 17v.1",
  search: "M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0M15 15l6 6",
  plus: "M4 12h16M12 4v16",
  close: "M5 5l14 14M5 19L19 5",
  minus: "M4 12h16",
  zoom: "M4 14v6h6m4-16h6v6M4 20l5-5m6-6 5-5",
  router: "M2 13h20v7H2zM6 16.5h.2m4 0h.2M18 13V9M14 6a6 6 0 0 1 8 0M3 13V5",
  mac: "M2 4h20v13H2zM12 17v4m-4 0h8",
  open: "M14 3h7v7M21 3 10 14M9 5H4v15h15v-5",
  shield: "M12 2 3 6v5q0 7 9 11 9-4 9-11V6zM8 12l3 3 5-6",
  refresh: "M21 11a9 9 0 1 0-2 7M21 4v7h-7",
  copy: "M9 9h12v12H9zM5 15H3V3h12v2",
};
function icon(name, size = 17) {
  return `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[name]}"/></svg>`;
}
document
  .querySelectorAll("[data-icon]")
  .forEach(
    (el) => (el.innerHTML = icon(el.dataset.icon, el.closest("nav") ? 18 : 15))
  );
const esc = (x) =>
  String(x ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
const colors = [
  "#1C1E22",
  "#4E7FD6",
  "#C8643B",
  "#5B6E80",
  "#6C55C9",
  "#2F7D63",
];
const modal = $("#modal");
let layout = "list",
  panel = true,
  advanced = false,
  mono = false,
  first = true;
let pendingSelection = "";
let state,
  ships = [],
  selected = "",
  tab = "ships",
  busy = false,
  toastTimer;
const current = () => ships.find((s) => s.Name === selected);
const domain = () => state.Config.Domains[selected] || "";
const connection = () => state.Config.Network;
const gateway = () => connection().Mode === "gateway";
const label = () => (gateway() ? "WireGuard" : "Direct");
function send(Action, data = {}) {
  if (busy) return;
  busy = true;
  window.webkit.messageHandlers.crusal.postMessage({ Action, ...data });
}
function toast(text) {
  const box = $("#toast");
  clearTimeout(toastTimer);
  box.textContent = text;
  box.hidden = false;
  toastTimer = setTimeout(() => (box.hidden = true), 3500);
}
function button(action, text, style = "secondary", symbol = "") {
  return `<button type="button" data-action="${action}" class="${style}">${
    symbol ? icon(symbol, 16) : ""
  }${text}</button>`;
}
function mark(s, large = false) {
  const point = s.Name.split("-").slice(0, 2).join("-");
  const bg = mono ? "#1C1E22" : colors[ships.indexOf(s) % colors.length];
  let inner;
  try {
    inner = sigil({
      point,
      size: 128,
      space: "none",
      background: bg,
      foreground: "#fff",
    });
  } catch {
    inner = esc(s.Title[0]);
  }
  return `<span class="sigil ${
    large ? "large" : ""
  }" style="background:${bg};color:white">${inner}</span>`;
}
function status(s) {
  return s.Port
    ? '<span class="state live">Running</span>'
    : '<span class="state">Unverified</span>';
}
const kv = (k, v) =>
  `<div class="keyval"><b>${k}</b><span>${esc(v)}</span></div>`;
const step = (i, title, text) =>
  `<div class="step"><i>${icon(i)}</i><div><b>${title}</b><p>${esc(
    text
  )}</p></div></div>`;
const heading = (title, action = "") =>
  `<div class="label">${title}${action}</div>`;
const empty = (i, title, body, action = "") =>
  `<div class="panel empty"><i>${icon(
    i,
    23
  )}</i><h3>${title}</h3><p class="muted">${body}</p>${action}</div>`;
function render() {
  $("#body").classList.toggle("closed", !panel);
  $("#list").className = layout;
  for (const b of document.querySelectorAll("#views button"))
    b.setAttribute("aria-pressed", b.dataset.action === layout);
  const conf = state.Config.Domains;
  const count = Object.keys(conf).length;
  const live = Object.keys(state.Enabled).length;
  const q = $("#search").value.toLowerCase().trim();
  const filtered = ships.filter(
    (s) =>
      (tab === "ships" || conf[s.Name]) &&
      [s.Title, s.Name, conf[s.Name]]
        .join(" ")
        .toLowerCase()
        .includes(q.replace(/^~/, ""))
  );
  if (!filtered.some((s) => s.Name === selected))
    selected = filtered[0]?.Name || "";
  $("h1").textContent = tab === "ships" ? "Ships" : "Domains";
  $("#total").textContent = ships.length;
  $("#count").textContent = count;
  $("#stats").textContent =
    (tab === "ships"
      ? ships.filter((s) => s.Port).length + " running"
      : count + " saved") + (live ? " · " + live + " enabled" : "");
  for (const b of document.querySelectorAll("nav button"))
    b.classList.toggle("active", b.dataset.action === tab);
  $("#search").placeholder = "Search " + tab;
  $("#list").innerHTML =
    filtered
      .map((s) => {
        const h = conf[s.Name];
        const enabled = !!state.Enabled[h];
        const title = esc(tab === "domains" ? h : s.Title);
        const subtitle = esc(tab === "domains" ? s.Title : "~" + s.Name);
        const manage = '<span class="manage">Manage</span>';
        const open = `<button class="ship" data-id="${esc(
          s.Name
        )}" aria-pressed="${panel && selected === s.Name}">${mark(s)}`;
        const text = `<span class="desc"><b class="truncate">${title}</b><span class="muted truncate">${subtitle}</span>`;
        if (layout === "table")
          return `${open}${text}</span>${status(s)}<span>${
            s.Port || "—"
          }</span><span class="truncate">${esc(h || "—")}</span><span>${
            enabled ? "Enabled" : "Off"
          }</span>${manage}</button>`;
        return `${open}${text}<span class="meta">${status(
          s
        )}<span class="truncate">${s.Port ? "· Port " + s.Port : ""} ${
          enabled ? "· Public" : h ? "· Paused" : ""
        }</span></span></span>${manage}</button>`;
      })
      .join("") ||
    (q
      ? empty(
          "search",
          "No results",
          "Try another ship name or domain.",
          button("clear", "Clear search")
        )
      : tab === "domains"
      ? empty(
          "globe",
          "No domains yet",
          "Assign a hostname to a ship. You can enable remote access later.",
          button("add", "Add domain", "primary", "plus")
        )
      : empty(
          "server",
          "No ships found",
          "Open Orraah on this Mac and start a ship. Once Landscape loads, refresh here.",
          button("refresh", "Refresh")
        ));
  if (filtered.length && layout === "table")
    $("#list").insertAdjacentHTML(
      "afterbegin",
      '<div class="th"><span>Ship</span><span>Status</span><span>Port</span><span>Domain</span><span>Access</span></div>'
    );
  renderDetail();
}
function renderDetail() {
  const s = current(),
    h = domain(),
    n = connection();
  const active = !!state.Enabled[h],
    gatewayMode = gateway();
  const dest = n.IP ? n.IP + ":8443" : "Choose a local address";
  if (!s) {
    $(
      "#detail"
    ).innerHTML = `<h2>Ship access</h2><p class="muted hint">Select a ship to see its connection and domain settings.</p>`;
    return;
  }
  const steps = gatewayMode
    ? step(
        "shield",
        "Pair your gateway",
        "Configure your server with the Mac’s public key and forward encrypted traffic to 10.88.0.2:8443."
      ) +
      step(
        "globe",
        "Point your domain to the gateway",
        "Set the A record to the gateway’s public IPv4 address."
      )
    : step(
        "globe",
        "Point your domain home",
        state.Config.Zone && h.endsWith(".ships." + state.Config.Zone)
          ? "Check the home record and wildcard in Domain setup."
          : "Set its DNS A record to your router’s public IPv4 address."
      ) +
      step(
        "router",
        n.Mapping ? "Automatic forwarding" : "Forward TCP port 443",
        n.Mapping
          ? state.RouterStatus ||
              "Crusal will request TCP 443 → 8443 when you enable access."
          : n.IP
          ? "Send it to " + dest + ". Reserve this address in your router."
          : "Choose this Mac’s address in Connection and forward to port 8443. Keep ship ports private."
      );
  const expiry = state.Expiry[h];
  const handshake = state.Handshake
    ? new Date(state.Handshake * 1000).toLocaleTimeString()
    : "Waiting for peer";
  $(
    "#detail"
  ).innerHTML = `<button class="dismiss" aria-label="Close details" data-action="dismiss">${icon(
    "close",
    14
  )}</button><div class="row identity">${mark(
    s,
    true
  )}<div class="grow"><h2 class="truncate">${esc(
    s.Title
  )}</h2><div class="muted truncate">~${esc(
    s.Name
  )}</div><div class="meta">${status(s)} ${
    s.Port ? "<span>· Port " + s.Port + "</span>" : ""
  }</div></div></div>
 <div class="tabs">${button(
   "overview",
   "Overview",
   !advanced ? "on" : ""
 )}${button("advanced", "Advanced", advanced ? "on" : "")}</div>
 <div ${advanced ? "hidden" : ""}>
 ${
   s.Port
     ? button("open", "Open Landscape", "primary full")
     : `<p class="hint port-issue" role="status">${esc(s.Issue)}</p>` +
       button("refresh", "Refresh ships", "secondary full", "refresh")
 }
 ${heading("Custom domain", h ? button("edit", "Edit", "link") : "")}
 ${
   h
     ? `<div class="panel">${kv("Hostname", h)}${kv(
         "Access",
         active ? "Enabled" : "Paused"
       )}${
         active
           ? kv(
               "HTTPS",
               expiry
                 ? "Certificate expires " +
                     new Date(expiry * 1000).toLocaleDateString()
                 : "Awaiting TLS handshake"
             )
           : ""
       }</div>`
     : button("edit", "Add domain", "secondary full", "plus")
 }
 ${heading("Connection", button("connection", "Change", "link"))}
 <div class="panel">${kv("Mode", label())}${kv(
    gatewayMode ? "Gateway" : "Forward to",
    gatewayMode ? n.Endpoint : dest
  )}${active && gatewayMode ? kv("Last handshake", handshake) : ""}${kv(
    "Ship web port",
    s.Port ? "127.0.0.1:" + s.Port : "Unavailable"
  )}</div>
 ${
   h && (active || s.Port)
     ? `<div class="row" style="margin-top:14px">${
         active
           ? button("stop", "Pause access", "danger full") +
             button("visit", "Open domain", "primary full", "open")
           : button("start", "Enable access", "primary full")
       }</div>`
     : ""
 }
 ${heading(
   active ? "Check your connection" : "Setup",
   button("guide", "View guide", "link")
 )}
 <div class="panel">${steps}${step(
    "shield",
    "Test from outside your Wi-Fi",
    h
      ? "Visit https://" +
          h +
          " over mobile data. Check the ship name before signing in."
      : "Enable access, then open the domain from a phone using mobile data."
  )}</div>
 <p class="hint">${
   active
     ? "An enabled route does not guarantee internet reachability."
     : "Saving a domain leaves remote access off."
 }</p></div>
 <div ${advanced ? "" : "hidden"}>
 ${heading("Local routing")}
 <div class="panel">${
   kv("Source", "Orraah") +
   kv("Route", h || "Unassigned") +
   kv("Status", active ? "Enabled" : "Local only") +
   kv("Web port", s.Port || "Unavailable") +
   kv(
     "HTTPS listener",
     active ? (gatewayMode ? "10.88.0.2:8443" : dest) : "Off for this ship"
   )
 }</div>
 ${heading("Transport", button("connection", "Configure", "link"))}
 <div class="panel">${
   kv("Mode", label()) +
   kv(
     "Certificate",
     expiry
       ? new Date(expiry * 1000).toLocaleDateString()
       : "No expiry recorded"
   )
 }</div>
 <p class="hint">The app checks the ship’s web listener before forwarding. A change in ports pauses access. Enable the route again after confirming its destination.</p>
 <div class="actions">${button("refresh", "Refresh", "secondary", "refresh")}${
    h ? button("edit", "Manage domain", "secondary") : ""
  }</div></div>`;
}
window.receive = (data) => {
  busy = false;
  if (data.Error && modal.open && data.Action !== "start") {
    $("#dialogError").textContent = data.Error;
    $("#dialogError").hidden = false;
    return;
  }
  if (data.Error && data.Action !== "status" && data.Action !== "start") {
    toast(data.Error);
    return;
  }
  const activePanel = modal.open ? modal.dataset.panel : "";
  if (
    modal.open &&
    data.Action !== "status" &&
    data.Action !== "probeStatus" &&
    (data.Action !== "diagnose" || activePanel === "checks")
  )
    modal.close();
  if (data.Action === "save") {
    panel = true;
    advanced = false;
    selected = pendingSelection;
    $("#search").value = "";
    if (layout === "table") layout = "list";
  }
  const prev = JSON.stringify(state);
  state = data;
  $("#error").hidden = !data.Error;
  $("#error").textContent = data.Error;
  ships = [...(data.Ships || [])];
  for (const name of Object.keys(data.Config.Domains)) {
    if (!ships.some((s) => s.Name === name))
      ships.push({
        Name: name,
        Title: "~" + name,
        Port: 0,
        Issue:
          "This ship is missing from Orraah. Check that it’s listed on this Mac and refresh.",
      });
  }
  if (first && ships.length) {
    selected = (ships.find((s) => s.Port) || ships[0]).Name;
    first = false;
  }
  if (data.Action !== "status" || prev !== JSON.stringify(data) || !selected)
    render();
  if (
    activePanel === "dns" &&
    ["zone", "connectDNS", "disconnectDNS", "cancelDNS"].includes(data.Action)
  )
    domainSetup();
  if (
    activePanel === "checks" &&
    ["diagnose", "probe", "probeStatus"].includes(data.Action)
  )
    checks();
  const notices = {
    save: "Domain saved with access paused",
    remove: "Domain removed",
    network: "Connection saved",
    start: "Route enabled. Test over mobile data.",
    stop: "Access paused",
    pause: "All routes paused",
  };
  if (!data.Error && notices[data.Action]) toast(notices[data.Action]);
};
function show(title, body, actions = "") {
  modal.dataset.panel = "";
  modal.innerHTML = `<div class="row"><h2 id="modalTitle" class="grow">${title}</h2>${button(
    "cancel",
    "",
    "",
    "close"
  )}</div>${body}<div hidden class="error" id="dialogError" role="alert"></div>${
    actions ? '<div class="actions">' + actions + "</div>" : ""
  }`;
  if (!modal.open) modal.showModal();
}
const cancel = () => button("cancel", "Cancel");
function edit(choose) {
  if (!ships.length) {
    toast("Open a ship in Orraah first.");
    return;
  }
  const s = choose
    ? current() && !domain()
      ? current()
      : ships.find((s) => !state.Config.Domains[s.Name]) ||
        current() ||
        ships[0]
    : current();
  show(
    choose ? "Add domain" : "Custom domain",
    `
 <label class="label" for="which">Ship</label>
 <select id="which">${ships
   .map(
     (r) =>
       `<option value="${esc(r.Name)}" ${r === s ? "selected" : ""}>${esc(
         r.Title
       )} · ~${esc(r.Name)}</option>`
   )
   .join("")}</select>
 <label for="host" class="label">Hostname</label>
 <input id="host" class="field" spellcheck="false" placeholder="ship.example.com" autocomplete="off" value="${esc(
   state.Config.Domains[s.Name]
 )}">
 <p class="hint">Use a subdomain you control. Set a shared domain under Domain setup to get suggestions. Saving changes pauses that route and leaves DNS untouched.</p>`,
    `<span class="grow" id="remove"></span>${cancel()}${button(
      "save",
      "Save domain",
      "primary"
    )}`
  );
  const update = () => {
    const id = $("#which").value;
    $("#remove").innerHTML = state.Config.Domains[id]
      ? button("remove", "Remove", "danger")
      : "";
    const suggestion = state.Config.Zone
      ? id + ".ships." + state.Config.Zone
      : "";
    $("#host").value = state.Config.Domains[id] || suggestion;
  };
  update();
  $("#which").onchange = update;
  $("#host").focus();
}
function flow(direct) {
  const steps = [
    ["globe", "Browser", "HTTPS"],
    direct
      ? ["router", "Router", "TCP 443"]
      : ["server", "Gateway", "WireGuard"],
    ["mac", "Crusal", "Port 8443"],
    ["server", "Urbit", current()?.Port ? "Port " + current().Port : "Ship"],
  ];
  return (
    '<div class="flow">' +
    steps
      .map(
        ([image, name, caption]) =>
          `<div><i>${icon(
            image,
            20
          )}</i><b>${name}</b><small>${caption}</small></div>`
      )
      .join("<span>→</span>") +
    "</div>"
  );
}
function network(mode = connection().Mode) {
  const n = connection(),
    direct = mode === "direct";
  const ips = state.IPs || [];
  const fields = direct
    ? `<p>Use your home router’s public IPv4 address. Visitors connect straight to this Mac. No VPN or rented server is required.</p>
 <div class="panel router-ip">${kv(
   "Detected router",
   state.Gateway || "No private IPv4 gateway"
 )}</div>
 <label for="ip" class="label">This Mac’s address</label><select id="ip">${
   ips.length > 1 ? '<option value="">Choose an address</option>' : ""
 }${ips
        .map(
          (ip) => `<option ${n.IP === ip ? "selected" : ""}>${esc(ip)}</option>`
        )
        .join("")}</select>
 <p class="hint">${
   ips.length
     ? "Reserve the address on your router. Never forward the ship ports."
     : "Connect this Mac to a private IPv4 network first."
 }</p>
 <label class="label" for="mapping">Port forwarding</label>
 <select id="mapping">${Object.entries(mappingNames)
   .map(
     ([id, text]) =>
       `<option value="${id}" ${
         (n.Mapping || "") === id ? "selected" : ""
       }>${text}</option>`
   )
   .join("")}</select>
 <div id="mapHelp"></div>`
    : `<p>Use your own public server. This Mac initiates the WireGuard connection. Your home router needs no inbound rule.</p>
 <label class="label" for="endpoint">Server IPv4 and UDP port</label>
 <input id="endpoint" class="field" value="${esc(
   n.Endpoint
 )}" placeholder="203.0.113.9:51820">
 <label class="label" for="key">Gateway public key</label>
 <input id="key" class="field" value="${esc(
   n.Key
 )}" placeholder="Base64 public key" spellcheck="false">
 ${heading("This Mac’s public key", button("copy", "Copy", "link", "copy"))}
 <div class="panel">${kv("", state.PublicKey)}</div>
 <p class="hint">Single Mac per gateway. Set the server to 10.88.0.1 and this peer to 10.88.0.2/32. Forward TCP 443 unchanged to 10.88.0.2:8443. HTTPS ends on the Mac.</p>`;
  show(
    "Connection",
    `<div class="segment">${button(
      "direct",
      "Direct",
      direct ? "chosen" : "",
      "router"
    )}${button(
      "gateway",
      "WireGuard",
      direct ? "" : "chosen",
      "shield"
    )}</div>${flow(direct)}${fields}
 <p class="hint">This setting applies to all ships. Keep the app running for remote access.</p>`,
    Object.keys(state.Enabled).length
      ? cancel() + button("pause", "Pause all to edit", "danger")
      : cancel() +
          button(
            direct ? "saveDirect" : "saveGateway",
            "Save connection",
            "primary"
          )
  );
  if (direct) {
    $("#mapping").onchange = mappingHelp;
    mappingHelp();
  }
}
const mappingNames = {
  "": "Manual · keep existing rule",
  upnp: "Automatic · UPnP",
  pcp: "Automatic · PCP",
  pmp: "Automatic · NAT-PMP",
};
function mappingHelp() {
  const mode = $("#mapping").value;
  $("#mapHelp").innerHTML = mode
    ? `
    <p class="hint">Use only on a trusted router with ${
      mappingNames[mode].split(" · ")[1]
    } already enabled. Keep Manual if TCP 443 already forwards to this Mac. ${
        mode === "pmp"
          ? "NAT-PMP can replace or remove an existing lease for this Mac’s port 8443. Only use it if that port is dedicated to Crusal."
          : ""
      }</p>
    <label class="check"><input id="mapConsent" type="checkbox">Allow Crusal to request and renew TCP 443 → 8443 while routes are active and request removal after the last route stops.</label>`
    : '<p class="hint">On your router, forward TCP 443 to port 8443 on this Mac. One rule covers all ships.</p>';
}
function domainSetup() {
  const zone = state.Config.Zone || "",
    connected = state.Config.DDNS;
  const locked = !!Object.keys(state.Enabled).length;
  const setup = zone
    ? `
    ${heading("One-time DNS records")}
    <div class="panel">
      ${kv(
        gateway() ? "A · home" : "A + Dynamic DNS · home",
        gateway() ? "Gateway IPv4" : "Your public IPv4"
      )}
      ${kv("CNAME · *.ships", "home." + zone)}
    </div>
    <p class="hint">Create these records at your DNS provider. Use a regular A record for a fixed address. Keep existing website and email records. Check that “home” and “*.ships” are free first.</p>
    ${heading("Namecheap Dynamic DNS")}
    ${
      gateway()
        ? '<p class="hint">Dynamic updates are idle in WireGuard mode.</p>'
        : connected
        ? `<div class="panel">${kv("Keychain", "Password saved")}${kv(
            "Status",
            state.DNSStatus || "Waiting for a matching ship"
          )}</div>`
        : '<p class="hint">Optional for a changing home IP. Enable Dynamic DNS in Namecheap → Advanced DNS. Connect with the domain’s Dynamic DNS password.</p>'
    }
    ${
      connected || !gateway()
        ? '<p class="hint">While a matching Direct route is active, Crusal checks ipify every five minutes and updates only home.' +
          esc(zone) +
          " through Namecheap. Disconnecting removes the password from Keychain and leaves DNS records in place.</p>"
        : ""
    }
    ${
      locked
        ? ""
        : connected
        ? button("disconnectDNS", "Disconnect Namecheap", "link")
        : gateway()
        ? ""
        : button("connectDNS", "Connect Namecheap", "link", "shield")
    }
  `
    : "";
  show(
    "Domain setup",
    `
    <p class="hint">Set a domain once. Add domain will suggest a hostname for each new ship. Existing assignments stay unchanged.</p>
    <label class="label" for="zone">Your domain</label>
    <input class="field" id="zone" value="${esc(zone)}" ${
      connected || locked ? "disabled" : ""
    } placeholder="example.org" spellcheck="false">
    <p class="hint" id="suggest"></p>
    ${
      locked
        ? '<p class="hint">Pause all routes in Settings before changing these settings.</p>'
        : ""
    }
    <div id="savedZone">${setup}</div>`,
    button("cancel", "Done") +
      (connected || locked
        ? ""
        : button("saveZone", "Save domain setup", "primary"))
  );
  modal.dataset.panel = "dns";
  const input = $("#zone");
  input.oninput = () => {
    const value = input.value.trim().toLowerCase();
    $("#suggest").textContent =
      "Example · " +
      (selected || "ship") +
      ".ships." +
      (value || "example.org");
    $("#savedZone").hidden = value !== zone;
  };
  input.oninput();
}
let probeTimer;
function checks() {
  const h = domain(),
    p = state.Probe || {},
    d = state.Checks || {};
  const active = !!state.Enabled[h];
  const testing = active && p.Host === h && p.Expires * 1000 > Date.now();
  const shown = d.Host === h && h;
  const rows =
    (gateway()
      ? kv("Gateway", connection().Endpoint)
      : kv("Router", state.Gateway || "No private default router") +
        kv(
          "Forwarding",
          state.RouterStatus || mappingNames[connection().Mapping || ""]
        ) +
        kv("Public IPv4", d.PublicIP || d.Problem || "Unchecked")) +
    (state.Config.DDNS ? kv("Namecheap", state.DNSStatus || "Idle") : "") +
    (state.Config.Zone
      ? kv("home." + state.Config.Zone, d.Home || "Unchecked") +
        kv("*.ships." + state.Config.Zone, d.Wildcard || "Unchecked")
      : "") +
    (h ? kv(h, shown ? d.Resolution : "Unchecked") : "");
  const phone =
    testing && p.Received
      ? '<p class="probe-ok">HTTPS request received. Confirm you used cellular data.</p>'
      : testing
      ? `<p class="hint">Turn off Wi-Fi on your phone. Scan this code over cellular within three minutes. No login needed.</p>
      ${
        state.QR
          ? `<img class="qr" src="${esc(state.QR)}" alt="One-time HTTPS test">`
          : ""
      }
      ${button("copyProbe", "Copy one-time test link", "link", "copy")}`
      : active
      ? button("probe", "Create phone test", "secondary", "shield")
      : '<p class="hint">Enable a ship’s route to test it from a phone on cellular data. DNS alone cannot confirm inbound access.</p>';
  show(
    "Test connection",
    `
    <p class="hint">${
      gateway()
        ? "Compare DNS with the saved gateway."
        : "Compare DNS with your public IPv4 using ipify."
    } This uses your Mac’s DNS resolver and makes no settings changes.</p>
    ${heading("Connection")}
    <div class="panel checks">${rows}</div>
    ${heading("External HTTPS")}${phone}`,
    button("cancel", "Done") +
      button("diagnose", "Run checks", "primary", "refresh")
  );
  modal.dataset.panel = "checks";
  clearTimeout(probeTimer);
  if (testing && !p.Received)
    probeTimer = setTimeout(() => {
      if (
        modal.open &&
        modal.dataset.panel === "checks" &&
        state.Probe?.URL === p.URL &&
        !busy
      )
        send("probeStatus");
    }, 3000);
}
function guide() {
  show(
    "How remote access works",
    `${flow(
      true
    )}<p class="hint">The two options differ in where the browser connects first. Both keep your ship and HTTPS keys on the Mac.</p>
 ${heading("Direct · your home router")}
 <div class="panel">
 ${step(
   "globe",
   "DNS points home",
   "Configure a wildcard in Domain setup or create an A record per ship. Namecheap can keep the shared home address current."
 )}
 ${step(
   "router",
   "One rule for every ship",
   "Forward TCP 443 to " +
     (connection().IP || "your Mac’s reserved address") +
     " on port 8443. The app uses the hostname to choose a ship."
 )}
 ${step(
   "shield",
   "Public access",
   "Your home address is visible. Anyone can reach each enabled ship’s web interface, including public apps. Urbit handles sign-in."
 )}
 </div>
 ${heading("WireGuard · your own gateway")}
 <div class="panel">${step(
   "server",
   "When your ISP blocks inbound traffic",
   "Point DNS to a public server you control. It passes HTTPS through a WireGuard tunnel to this Mac. Visitors do not need a VPN."
 )}</div>
 <p class="hint">If the router’s WAN address is private or shared by your ISP, Direct may be unavailable. Manual keeps your router rule intact. Automatic forwarding and Namecheap updates are optional.</p>`,
    button("cancel", "Done") +
      button("connection", "Connection settings", "primary")
  );
}
function confirmAccess() {
  const n = connection();
  if (!gateway() && !(state.IPs || []).includes(n.IP)) {
    network();
    return;
  }
  show(
    "Enable public access?",
    `<p class="hint">Only enable access for a domain you own. Anyone who reaches this domain can visit the ship’s web interface and any public apps.</p>
 <div class="panel" style="margin-top:14px">${kv("Ship", "~" + selected)}${kv(
      "Domain",
      domain()
    )}${kv(label(), gateway() ? n.Endpoint : n.IP + ":8443")}</div>
 ${
   !gateway() && n.Mapping
     ? `<p class="hint">${
         mappingNames[n.Mapping]
       } will request TCP 443 on ${esc(n.Router)} for all enabled ships.</p>`
     : ""
 }
 ${
   !gateway() &&
   state.Config.DDNS &&
   domain().endsWith(".ships." + state.Config.Zone)
     ? `<p class="hint">Namecheap will keep home.${esc(
         state.Config.Zone
       )} pointing at your public IPv4.</p>`
     : ""
 }
 <p class="hint">The first HTTPS connection requests a public certificate, which can disclose the hostname in public logs. Quitting pauses access.</p>
 <label class="check"><input type="checkbox" id="consent">I control this domain and agree to the Let’s Encrypt subscriber agreement.</label>
 ${button("terms", "Read the agreement", "link", "open")}`,
    cancel() + button("confirm", "Enable access", "primary")
  );
  const b = $("[data-action=confirm]");
  b.disabled = true;
  $("#consent").onchange = () => (b.disabled = !$("#consent").checked);
}
// Keep this list explicit. Never copy registry entries, free-form errors or network settings.
function testSummary() {
  return [
    "Crusal " + $("#version").textContent,
    "macOS " + (state.OSVersion || "unknown") + " (Apple Silicon)",
    "Connection: " + label(),
    "Orraah registry: " +
      (state.Action === "status" && state.Error ? "check failed" : "loaded"),
    "Verified ships: " +
      ships.filter((s) => s.Port).length +
      " of " +
      ships.length,
    "Saved domains: " + Object.keys(state.Config.Domains).length,
    "Enabled routes: " + Object.keys(state.Enabled).length,
  ].join("\n");
}
function native(action, value = "") {
  window.webkit.messageHandlers.windowAction.postMessage({ action, value });
}
document.addEventListener("click", (e) => {
  const el = e.target.closest("button");
  if (!el) return;
  if (el.dataset.id) {
    selected = el.dataset.id;
    advanced = false;
    panel = true;
    if (layout === "table") layout = "list";
    render();
    return;
  }
  const act = el.dataset.action;
  if (["zoom", "hide", "minimize", "terms"].includes(act)) return native(act);
  if (!state) return;
  switch (act) {
    case "summary":
      native("copy", testSummary());
      el.textContent = "Copied";
      break;
    case "feedback":
      native("feedback");
      break;
    case "settings":
      show(
        "Settings",
        `${heading(
          "Appearance"
        )}<label class="check"><input id="mono" type="checkbox" ${
          mono ? "checked" : ""
        }>Use colorless sigils</label>
 ${heading("Remote access")}<div class="panel">${
          kv("Connection", label()) +
          kv("Enabled routes", Object.keys(state.Enabled).length)
        }</div>
 <p class="hint">Closing this window leaves Crusal running. Quitting with ⌘Q pauses every route. Reopen from the Dock.</p>
 ${heading("Beta feedback")}
 <p class="hint">Review the summary before posting a public issue. It omits ship names, domains, addresses and keys.</p>
 <pre id="summary">${esc(testSummary())}</pre>
 <div class="row feedback">${button(
   "summary",
   "Copy test summary",
   "secondary",
   "copy"
 )}${button("feedback", "Report on GitHub", "link", "open")}</div>`,
        (Object.keys(state.Enabled).length
          ? button("pause", "Pause all", "danger")
          : "") + button("cancel", "Done", "primary")
      );
      $("#mono").onchange = () => {
        mono = $("#mono").checked;
        render();
      };
      break;
    case "dismiss":
      panel = false;
      render();
      break;
    case "overview":
    case "advanced":
      advanced = act === "advanced";
      renderDetail();
      break;
    case "tiles":
    case "list":
    case "table":
      layout = act;
      if (act === "table") panel = false;
      render();
      break;
    case "ships":
    case "domains":
      tab = act;
      $("#search").value = "";
      render();
      break;
    case "add":
    case "edit":
      edit(act === "add");
      break;
    case "save":
      pendingSelection = $("#which").value;
      send("save", { Name: pendingSelection, Domain: $("#host").value });
      break;
    case "remove": {
      const id = $("#which").value;
      show(
        "Remove domain?",
        `<p class="hint">Pause access and forget ${esc(
          state.Config.Domains[id]
        )}. Remember to remove any unused DNS records.</p>`,
        cancel() + button("forget", "Remove", "danger")
      );
      $("#modal").dataset.remove = id;
      break;
    }
    case "forget":
      send("remove", { Name: modal.dataset.remove });
      break;
    case "dns":
      domainSetup();
      break;
    case "saveZone":
      send("zone", { Domain: $("#zone").value });
      break;
    case "connectDNS":
    case "disconnectDNS":
      send(act, { Consent: true, Domain: state.Config.Zone });
      break;
    case "checks":
      checks();
      break;
    case "diagnose":
    case "probe":
      if (!busy) {
        el.disabled = true;
        el.textContent = "Checking…";
        send(act, { Name: selected });
      }
      break;
    case "copyProbe":
      native("copy", state.Probe.URL);
      el.textContent = "Copied";
      break;
    case "connection":
      network();
      break;
    case "direct":
    case "gateway":
      network(act);
      break;
    case "saveDirect":
      if ($("#mapping").value && !$("#mapConsent").checked) {
        $("#dialogError").textContent =
          "Confirm port forwarding or select Manual.";
        $("#dialogError").hidden = false;
        break;
      }
      send("network", {
        Network: {
          ...connection(),
          Mode: "direct",
          IP: $("#ip").value,
          Mapping: $("#mapping").value,
        },
        Consent: $("#mapConsent")?.checked || false,
      });
      break;
    case "saveGateway":
      send("network", {
        Network: {
          ...connection(),
          Mode: "gateway",
          Key: $("#key").value.trim(),
          Endpoint: $("#endpoint").value.trim(),
        },
      });
      break;
    case "guide":
      guide();
      break;
    case "copy":
      native("copy", state.PublicKey);
      el.textContent = "Copied";
      break;
    case "open":
      native("open", String(current().Port));
      break;
    case "visit":
      native("visit", domain());
      break;
    case "start":
      confirmAccess();
      break;
    case "confirm":
      send("start", {
        Consent: $("#consent").checked,
        Name: selected,
        Domain: domain(),
        Network: connection(),
      });
      break;
    case "pause":
    case "stop":
      send(act, { Name: selected });
      break;
    case "clear":
      $("#search").value = "";
      render();
      break;
    case "refresh":
      send("status");
      toast("Refreshing Orraah ships…");
      break;
    case "cancel":
      modal.close();
      render();
      break;
  }
});
$("#search").oninput = () => state && render();
$("#titlebar").onmousedown = (e) => {
  if (!e.target.closest("button")) native("drag");
};
document.onkeydown = (e) => {
  if (e.key === "Enter" && e.target.id === "host")
    $("[data-action=save]").click();
  if ((e.metaKey || e.ctrlKey) && e.key === "f" && !modal.open) {
    e.preventDefault();
    $("#search").focus();
  }
};
send("status");
setInterval(() => {
  if (!modal.open && !document.hidden) send("status");
}, 10000);
