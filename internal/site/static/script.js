"use strict";
/* OverTheSkins docs + playground. Vanilla JS, no dependencies. */
(() => {
  const PLAYER = "MegalodonUwU"; // default preview player
  const NAME_RE = /^[A-Za-z0-9_]{1,16}$/;
  let player = PLAYER;
  const DEFAULT_BASE = ""; // "" = same origin as this page. Override with ?api=https://host or the header field.

  /* ---------- API description (single source of truth for docs and playground) ---------- */
  const TYPES = [
    { id: "avatar", name: "Avatar", size: 64, desc: "Front of the head with the hat layer." },
    { id: "bust", name: "Bust", size: 100, desc: "Head and shoulders, second layer included." },
    { id: "body", name: "Body", size: 100, desc: "Full body, front or back." },
    { id: "pfp", name: "Profile picture", size: 128, desc: "Styled profile picture." },
    { id: "3dpfp", name: "3D profile picture", size: 256, desc: "Rendered 3D figure with adjustable camera." },
    { id: "isohead", name: "Isometric head", size: 256, desc: "Head in isometric projection." },
    { id: "isobust", name: "Isometric bust", size: 256, desc: "Bust in isometric projection." },
    { id: "isobody", name: "Isometric body", size: 256, desc: "Body in isometric projection." },
    { id: "mini", name: "Mini", size: 128, desc: "Chibi figure with toggleable layers." },
    { id: "drops", name: "Drops", size: 128, desc: "Figure with a drop shadow." },
  ];
  const IMG = TYPES.map(t => t.id);
  const RAW = ["skin", "download"];
  const ISO = ["3dpfp", "isohead", "isobust", "isobody"];
  const BODYLIKE = ["bust", "body", "pfp", "mini", "drops"];
  const AAABLE = [...ISO, "mini", "drops"];
  const LAYERED = [...AAABLE, "bust", "body", "pfp"];
  const LAYERS = ["hat", "jacket", "sleeves", "pants", "lsleeve", "rsleeve", "lpants", "rpants"];

  const PARAMS = [
    { name: "size", kind: "num", min: 8, max: 512, types: IMG, vals: "8 to 512", doc: "Output size in pixels. Also accepted as a path segment: /bust/{username}/200 or /bust/{username}/200.png, and /{username}/200 for avatar." },
    { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: 1, types: IMG, vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
    { name: "x", kind: "num", min: -2048, max: 2048, types: IMG, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
    { name: "y", kind: "num", min: -2048, max: 2048, types: IMG, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
    { name: "model", kind: "sel", opts: ["slim", "classic"], types: IMG.filter(t => t !== "avatar" && t !== "pfp"), vals: "slim, classic", doc: "Override the detected arm model." },
    { name: "view", kind: "sel", opts: ["front", "back"], types: BODYLIKE, vals: "front, back", doc: "Which side to show." },
    { name: "mirror", kind: "sel", opts: ["left", "right"], types: BODYLIKE, vals: "left, right", doc: "Mirror the figure." },
    { name: "yaw", kind: "num", min: -360, max: 360, types: ISO, vals: "-360 to 360", doc: "Camera rotation around the figure." },
    { name: "pitch", kind: "num", min: -90, max: 90, types: ISO, vals: "-90 to 90", doc: "Camera tilt." },
    { name: "layers", kind: "layers", types: LAYERED, vals: LAYERS.join(", "), doc: "Set to 0 to hide that skin layer." },
    { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], types: AAABLE, vals: "off, 1 to 4", doc: "Anti-aliasing level. Also accepted as antialias." },
    { name: "priority", kind: "global", types: ["all"], vals: "digits, e.g. 213", doc: "Source order: 1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix. Unlisted sources follow as fallbacks." },
    { name: "default", kind: "global", types: ["all"], vals: "404", doc: "Return 404 for unknown players instead of the Steve skin." },
  ];
  // "local" fields shape the URL or the snippet but are never sent as query parameters.
  const URLSTYLE = { name: "urlstyle", label: "size in URL", kind: "sel", local: true, types: IMG,
    opts: t => t === "avatar" ? ["path", "png", "shorthand"] : ["path", "png"],
    names: { path: "/{size} in path", png: "/{size}.png in path", shorthand: "/{username}/{size} shorthand" } };
  const V3D = [
    { name: "width", kind: "num", min: 120, max: 1200, local: true, ph: "320", label: "iframe width" },
    { name: "height", kind: "num", min: 120, max: 1200, local: true, ph: "420", label: "iframe height" },
    { name: "animation", kind: "sel", opts: ["walk", "run", "idle", "wave", "fly", "crouch", "none"], def: "walk" },
    { name: "rotate", kind: "sel", opts: ["true", "false"], def: "true" },
    { name: "bg", kind: "text", ph: "transparent or RRGGBB" },
  ];

  const ROUTES = [
    ["/{type}/{username}[/{size}][.png]", "Render an image. Size 8 to 512 or ?size=."],
    ["/{username}/{size}", "Shorthand for avatar."],
    ["/3d/{username}", "Interactive 3D viewer page."],
    ["/skin/{username}", "Raw texture. Header X-Skin-Model: slim or classic."],
    ["/download/{username}", "Raw texture as a file download."],
    ["/health", "Health check."],
  ];

  const EXAMPLES = [
    { title: "Back view", type: "body", q: { view: "back" } },
    { title: "Slim arms", type: "bust", q: { model: "slim" } },
    { title: "Zoom and shift", type: "avatar", q: { scale: "1.6", x: "-10", y: "20" } },
    { title: "Turn the camera", type: "isobody", q: { yaw: "-40", pitch: "25" } },
    { title: "Hide the hat", type: "mini", q: { hat: "0", jacket: "0" } },
    { title: "Source order", type: "avatar", q: { priority: "21" } },
  ];

  /* ---------- helpers ---------- */
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const h = (tag, attrs = {}, ...kids) => {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "class") el.className = v;
      else if (k === "text") el.textContent = v;
      else if (v !== false && v != null) el.setAttribute(k, v === true ? "" : v);
    }
    for (const k of kids) el.append(k);
    return el;
  };
  const debounce = (fn, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };

  /* ---------- base URL ---------- */
  const baseInput = $("#base");
  const qs = new URLSearchParams(location.search);
  baseInput.value = (qs.get("api") || localStorage.getItem("ots-base") || DEFAULT_BASE).replace(/\/+$/, "");
  const apiBase = () => baseInput.value.trim().replace(/\/+$/, "");
  const shownBase = () => apiBase() || location.origin;

  function buildUrl(type, user, query, base = apiBase()) {
    const u = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) if (v !== "" && v != null) u.set(k, v);
    const s = u.toString();
    return `${base}/${type}/${encodeURIComponent(user)}${s ? "?" + s : ""}`;
  }

  /* ---------- tabs ---------- */
  const tabs = $$('[role=tab]');
  const panels = { "tab-docs": $("#panel-docs"), "tab-play": $("#panel-play") };
  let playReady = false;

  function selectTab(tab, { focus = false, hash = true } = {}) {
    for (const t of tabs) {
      const on = t === tab;
      t.setAttribute("aria-selected", on);
      t.tabIndex = on ? 0 : -1;
      panels[t.id].hidden = !on;
    }
    if (focus) tab.focus({ preventScroll: true });
    if (!(tab.id === 'tab-docs' && location.hash.startsWith('#d-'))) scrollTo(0, 0);
    if (hash && !(tab.id === "tab-play" && location.hash.startsWith("#playground"))) history.replaceState(null, "", tab.id === "tab-play" ? "#playground" : "#docs");
    if (tab.id === "tab-play") initPlayground();
    document.title = (tab.id === "tab-play" ? "Playground" : "Documentation") + " · OverTheSkins API";
  }
  tabs.forEach(t => t.addEventListener("click", () => selectTab(t)));
  $(".tabs").addEventListener("keydown", e => {
    const i = tabs.indexOf(document.activeElement);
    if (i < 0) return;
    const to = { ArrowRight: (i + 1) % tabs.length, ArrowLeft: (i + tabs.length - 1) % tabs.length, Home: 0, End: tabs.length - 1 }[e.key];
    if (to == null) return;
    e.preventDefault();
    selectTab(tabs[to], { focus: true });
  });
  function routeFromHash() {
    const hash = location.hash;
    if (hash.startsWith("#playground")) {
      if (playReady && loadFromHash()) syncAll();
      selectTab($("#tab-play"), { hash: false });
    } else {
      selectTab($("#tab-docs"), { hash: false });
      if (hash.length > 1) $(CSS.escape ? "#" + CSS.escape(hash.slice(1)) : hash)?.scrollIntoView();
    }
  }
  addEventListener("hashchange", routeFromHash);

  /* ---------- lazy previews ---------- */
  const lazy = new IntersectionObserver(entries => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      lazy.unobserve(e.target);
      loadThumb(e.target);
    }
  }, { rootMargin: "250px" });

  function loadThumb(box) {
    const img = $("img", box);
    box.classList.add("wait");
    img.onload = () => { box.classList.remove("wait", "err"); img.classList.add("ok"); };
    img.onerror = () => { box.classList.remove("wait"); box.classList.add("err"); };
    img.alt = img.dataset.alt.replace("{p}", player);
    img.src = buildUrl(img.dataset.type, player, JSON.parse(img.dataset.q), apiBase());
  }
  function thumb(type, query, alt) {
    const box = h("div", { class: "thumb" });
    box.append(h("img", { alt: alt.replace("{p}", player), width: 200, height: 200, decoding: "async", "data-type": type, "data-q": JSON.stringify(query), "data-alt": alt }));
    lazy.observe(box);
    return box;
  }
  function resetThumbs() {
    $$(".thumb").forEach(b => {
      const img = $("img", b);
      img.classList.remove("ok"); img.removeAttribute("src");
      b.classList.remove("err", "wait");
      lazy.observe(b);
    });
  }

  /* ---------- docs rendering ---------- */
  function renderDocs() {
    const grid = $("#type-grid");
    for (const t of TYPES) {
      const q = { size: 200 };
      grid.append(h("div", { class: "card" },
        thumb(t.id, q, `${t.name} preview of {p}`),
        h("div", { class: "meta" },
          h("b", { text: t.name }),
          h("p", { text: `${t.desc} Default size ${t.size}.` }),
          h("code", { text: `/${t.id}/{username}` }),
          openBtn(t.id, {}))));
    }
    const rl = $("#route-list");
    for (const [p, d] of ROUTES) rl.append(h("div", { class: "route" }, h("span", { class: "verb", text: "GET" }), h("code", { text: p }), h("span", { text: d })));

    const rows = $("#param-rows");
    for (const p of PARAMS) {
      const applies = p.types[0] === "all" ? "all" : p.types.length === IMG.length ? "all images" : p.types.join(", ");
      rows.append(h("tr", {}, h("td", {}, h("code", { text: p.name })), h("td", { text: p.vals }), h("td", { text: applies }), h("td", { text: p.doc })));
    }

    const eg = $("#example-grid");
    for (const e of EXAMPLES) {
      const q = { size: 200, ...e.q };
      eg.append(h("div", { class: "card" },
        thumb(e.type, q, `${e.title} example for {p}`),
        h("div", { class: "meta" },
          h("b", { text: e.title }),
          h("code", { class: "ex-url", "data-type": e.type, "data-q": JSON.stringify(e.q), text: buildUrl(e.type, player, e.q, "") }),
          openBtn(e.type, e.q))));
    }

    fillSnippets();
    $$("pre[data-copy]").forEach(pre => {
      const b = h("button", { type: "button", class: "copy", text: "Copy", "aria-label": "Copy code" });
      b.addEventListener("click", () => copy(pre.querySelector("code").textContent, b));
      pre.append(b);
    });

    const docUser = $("#doc-user");
    const applyPlayer = debounce(() => {
      const v = docUser.value.trim();
      docUser.setAttribute("aria-invalid", !NAME_RE.test(v));
      if (!NAME_RE.test(v) || v === player) return;
      player = v;
      fillSnippets();
      $$(".ex-url").forEach(c => c.textContent = buildUrl(c.dataset.type, player, JSON.parse(c.dataset.q), ""));
      resetThumbs();
      const vf = $("#doc-viewer iframe");
      if (vf) vf.src = `${apiBase()}/3d/${encodeURIComponent(player)}?animation=walk`;
      if (playReady) { state.user = player; syncAll(); }
    }, 400);
    docUser.addEventListener("input", applyPlayer);

    $("#load-3d").addEventListener("click", () => {
      const box = $("#doc-viewer");
      box.replaceChildren(h("iframe", { title: `3D viewer for ${player}`, src: `${apiBase()}/3d/${encodeURIComponent(player)}?animation=walk` }));
    });

    // highlight the current section in the table of contents
    const links = new Map($$(".toc a").map(a => [a.getAttribute("href").slice(1), a]));
    const spy = new IntersectionObserver(es => {
      for (const e of es) if (e.isIntersecting) {
        links.forEach(a => a.removeAttribute("aria-current"));
        links.get(e.target.id)?.setAttribute("aria-current", "true");
      }
    }, { rootMargin: "-20% 0px -70% 0px" });
    links.forEach((_, id) => { const s = document.getElementById(id); if (s) spy.observe(s); });
  }
  function fillSnippets() {
    $$("[data-base]").forEach(s => s.textContent = shownBase());
    $$("[data-player]").forEach(s => s.textContent = player);
  }
  function openBtn(type, q) {
    const b = h("button", { type: "button", class: "btn small", text: "Open in playground" });
    b.addEventListener("click", () => {
      state.type = type; state.p = { ...q }; state.priority = q.priority || ""; delete state.p.priority;
      selectTab($("#tab-play"), { focus: true });
      if (playReady) { syncAll(); }
    });
    return b;
  }

  async function copy(text, flashEl) {
    try { await navigator.clipboard.writeText(text.trim()); } catch {
      const ta = h("textarea"); ta.style.cssText = "position:fixed;opacity:0"; ta.value = text.trim();
      document.body.append(ta); ta.select(); document.execCommand("copy"); ta.remove();
    }
    const btn = flashEl.tagName === "BUTTON" ? flashEl : null;
    if (btn) { const o = btn.textContent; btn.textContent = "Copied"; btn.setAttribute("aria-live", "polite"); setTimeout(() => btn.textContent = o, 1200); }
  }

  /* ---------- playground ---------- */
  const state = { type: "bust", user: PLAYER, priority: "", default404: false, p: {} };
  const typeSel = $("#f-type"), userIn = $("#f-user"), prioIn = $("#f-priority"), dyn = $("#dyn");
  const form = $("#form");
  const out = $("#out"), out3d = $("#out3d"), status = $("#status");
  let ctl = null, objUrl = null, seq = 0;

  function paramsFor(type) {
    if (type === "3d") return V3D;
    if (RAW.includes(type)) return [];
    const ps = PARAMS.filter(p => p.kind !== "global" && p.types.includes(type));
    ps.splice(ps.findIndex(p => p.name === "size") + 1, 0, URLSTYLE);
    return ps;
  }
  function queryFor(share) {
    const q = {};
    for (const p of paramsFor(state.type)) {
      if (p.local && !share) continue;
      if (p.kind === "layers") { for (const l of LAYERS) if (state.p[l] === "0") q[l] = "0"; continue; }
      const v = state.p[p.name];
      if (v === "" || v == null) continue;
      if (p.kind === "range" && Number(v) === p.def) continue;
      if (p.def != null && p.kind === "sel" && v === p.def) continue;
      q[p.name] = v;
    }
    if (state.priority) q.priority = state.priority;
    if (state.default404 && state.type !== "3d") q.default = "404";
    return q;
  }

  function field(p) {
    const id = "p-" + p.name;
    const val = state.p[p.name] ?? "";
    const wrap = h("div", { class: "field" });
    const set = v => { state.p[p.name] = v; update(); };
    if (p.kind === "layers") {
      const fs = h("fieldset", {}, h("legend", { text: "Hide layers" }));
      const g = h("div", { class: "layers" });
      for (const l of LAYERS) {
        const cb = h("input", { type: "checkbox", id: "l-" + l });
        cb.checked = state.p[l] === "0";
        cb.addEventListener("change", () => { state.p[l] = cb.checked ? "0" : ""; update(); });
        g.append(h("label", { class: "check", for: "l-" + l }, cb, l));
      }
      fs.append(g); return fs;
    }
    wrap.append(h("label", { for: id, text: p.label || p.name }));
    let el;
    if (p.kind === "sel") {
      el = h("select", { id });
      el.append(h("option", { value: "", text: "default" }));
      const opts = typeof p.opts === "function" ? p.opts(state.type) : p.opts;
      for (const o of opts) el.append(h("option", { value: o, text: p.names?.[o] || o }));
      el.value = val;
      el.addEventListener("change", () => set(el.value));
    } else if (p.kind === "range") {
      const cur = val === "" ? p.def : val;
      const o = h("output", { text: cur });
      el = h("input", { id, type: "range", min: p.min, max: p.max, step: p.step, value: cur });
      el.addEventListener("input", () => { o.textContent = el.value; set(el.value); });
      wrap.firstChild.append(" ", o);
    } else if (p.kind === "num") {
      el = h("input", { id, type: "number", min: p.min, max: p.max, step: 1, placeholder: p.name === "size" ? `default ${TYPES.find(t => t.id === state.type)?.size ?? ""}` : "0", value: val });
      el.addEventListener("input", () => set(el.value));
    } else {
      el = h("input", { id, type: "text", placeholder: p.ph || "", value: val, spellcheck: "false" });
      el.addEventListener("input", () => set(el.value.trim()));
    }
    wrap.append(el);
    return wrap;
  }

  function renderControls() {
    const ps = paramsFor(state.type);
    dyn.replaceChildren();
    const frame = ps.filter(p => ["x", "y"].includes(p.name)), cam = ps.filter(p => ["yaw", "pitch"].includes(p.name));
    const rest = ps.filter(p => !frame.includes(p) && !cam.includes(p));
    for (const p of rest) dyn.append(field(p));
    for (const g of [frame, cam]) if (g.length) dyn.append(h("div", { class: "pair" }, ...g.map(field)));
  }

  function syncAll() {
    form.elements.default404.closest("label").hidden = state.type === "3d";
    typeSel.value = state.type; userIn.value = state.user; prioIn.value = state.priority;
    form.elements.default404.checked = state.default404;
    renderControls(); update();
  }

  function urlFor(base) {
    const q = queryFor(), user = state.user || player, style = state.p.urlstyle, size = state.p.size;
    if (IMG.includes(state.type) && size && style) {
      delete q.size;
      const u = new URLSearchParams(q).toString(), tail = u ? "?" + u : "", n = encodeURIComponent(user);
      if (style === "shorthand" && state.type === "avatar") return `${base}/${n}/${size}${tail}`;
      return `${base}/${state.type}/${n}/${size}${style === "png" ? ".png" : ""}${tail}`;
    }
    return buildUrl(state.type, user, q, base);
  }
  function snippets() {
    const url = urlFor(shownBase());
    const is3d = state.type === "3d", name = state.user || player;
    const w = state.p.width || 320, ht = state.p.height || 420;
    return {
      url,
      html: is3d ? `<iframe src="${url}" width="${w}" height="${ht}" loading="lazy"></iframe>`
        : state.type === "download" ? `<a href="${url}" download>Download ${name}'s skin</a>`
        : `<img src="${url}" alt="${name}">`,
      curl: state.type === "download" ? `curl -OJ "${url}"` : `curl -o ${is3d ? "viewer.html" : state.type + ".png"} "${url}"`,
      fetchUrl: urlFor(apiBase()),
    };
  }

  const refresh = debounce(async () => {
    const my = ++seq;
    ctl?.abort(); ctl = new AbortController();
    const { fetchUrl } = snippets();
    const t0 = performance.now();
    const setStatus = (msg, err) => { status.textContent = msg; status.classList.toggle("err", !!err); };
    if (!NAME_RE.test(state.user)) { setStatus("Player names are 1 to 16 letters, digits or underscores.", true); return; }

    if (state.type === "3d") {
      out.hidden = true; out3d.hidden = false;
      out3d.style.height = (state.p.height || 440) + "px";
      out3d.style.maxWidth = state.p.width ? state.p.width + "px" : "";
      out3d.src = fetchUrl;
      setStatus("3D viewer loaded. Drag to rotate.");
      return;
    }
    out3d.hidden = true; out3d.removeAttribute("src");
    out.toggleAttribute("data-raw", RAW.includes(state.type));
    setStatus("Rendering…");
    try {
      const res = await fetch(fetchUrl, { signal: ctl.signal });
      if (my !== seq) return;
      if (!res.ok) {
        const text = (await res.text()).trim().slice(0, 200);
        out.hidden = true;
        setStatus(`${res.status} ${text || res.statusText}`, true);
        return;
      }
      const blob = await res.blob();
      if (my !== seq) return;
      if (objUrl) URL.revokeObjectURL(objUrl);
      objUrl = URL.createObjectURL(blob);
      out.src = objUrl; out.hidden = false;
      setStatus(`${res.status} · ${blob.type || "image"} · ${(blob.size / 1024).toFixed(1)} KB · ${Math.round(performance.now() - t0)} ms`);
    } catch (err) {
      if (err.name === "AbortError") return;
      // Most likely CORS blocked fetch; plain <img> loading still works.
      out.onerror = () => { out.hidden = true; setStatus("Could not reach the API. Check the base URL.", true); };
      out.onload = () => setStatus("Loaded (response details hidden by CORS).");
      out.src = fetchUrl; out.hidden = false;
    }
  }, 250);

  function update() {
    const s = snippets();
    $("#o-url code").textContent = s.url;
    $("#o-html code").textContent = s.html;
    $("#o-curl code").textContent = s.curl;
    const sp = new URLSearchParams({ t: state.type, u: state.user, ...queryFor(true) });
    if (!$("#panel-play").hidden) history.replaceState(null, "", "#playground?" + sp);
    $("#o-share code").textContent = location.origin + location.pathname + "#playground?" + sp;
    refresh();
  }

  function loadFromHash() {
    const m = location.hash.match(/^#playground\?(.*)$/);
    if (!m) return false;
    const sp = new URLSearchParams(m[1]);
    const t = sp.get("t");
    if (t && (t === "3d" || RAW.includes(t) || IMG.includes(t))) state.type = t;
    if (NAME_RE.test(sp.get("u") || "")) state.user = sp.get("u");
    state.p = {};
    for (const p of paramsFor(state.type)) {
      if (p.kind === "layers") { for (const l of LAYERS) if (sp.get(l) === "0") state.p[l] = "0"; }
      else if (sp.has(p.name)) state.p[p.name] = sp.get(p.name);
    }
    state.priority = (sp.get("priority") || "").replace(/[^1-4]/g, "").slice(0, 4);
    state.default404 = sp.get("default") === "404";
    return true;
  }

  function initPlayground() {
    if (playReady) { update(); return; }
    playReady = true;
    if (!loadFromHash()) state.user = player;
    typeSel.append(...TYPES.map(t => h("option", { value: t.id, text: `${t.name} (${t.id})` })), h("option", { value: "3d", text: "3D viewer (3d)" }), h("option", { value: "skin", text: "Raw texture (skin)" }), h("option", { value: "download", text: "Texture download (download)" }));
    typeSel.addEventListener("change", () => { state.type = typeSel.value; state.p = {}; form.elements.default404.closest("label").hidden = state.type === "3d"; renderControls(); update(); });
    userIn.addEventListener("input", () => { state.user = userIn.value.trim(); update(); });
    prioIn.addEventListener("input", () => { prioIn.value = prioIn.value.replace(/[^1-4]/g, ""); state.priority = prioIn.value; update(); });
    form.elements.default404.addEventListener("change", e => { state.default404 = e.target.checked; update(); });
    $("#reset").addEventListener("click", () => {
      Object.assign(state, { type: "bust", user: player, priority: "", default404: false, p: {} });
      syncAll();
    });
    form.addEventListener("submit", e => e.preventDefault());
    $$("[data-copy-target]").forEach(b => b.addEventListener("click", () => copy($("#" + b.dataset.copyTarget).textContent, b)));
    syncAll();
  }

  baseInput.addEventListener("change", () => {
    localStorage.setItem("ots-base", apiBase());
    $$("[data-base]").forEach(s => s.textContent = shownBase());
    resetThumbs();
    if (playReady) update();
  });

  renderDocs();
  routeFromHash();
})();
