// Bothy works without this file. The file adds speed: links, forms and searches
// do not load the full page again, and pages stay up to date.
//
//   bothy.go(url)                 open a page of this app
//   bothy.refresh()               load this page again in place
//   await bothy.do(name, input)   run an action; returns its result
//   bothy.toast(text)             show a short message
//   bothy.mount(selector, fn)     run fn(element) for each match, now and later;
//                                 fn can return a function that cleans up
"use strict";
(() => {
  const $$ = (s, root = document) => root.querySelectorAll(s);
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  let stream = null, streamID = "", reacting = false, latest = 0, busy = false, again = false, acting = 0;

  // ---- Requests ----

  let working = 0;
  async function load(url, options = {}) {
    const slow = setTimeout(() => document.documentElement.setAttribute("data-busy", ""), 250);
    working++;
    try {
      const res = await fetch(url, options);
      return { res, text: await res.text() };
    } finally {
      clearTimeout(slow);
      if (!--working) document.documentElement.removeAttribute("data-busy");
    }
  }
  const isPage = r => (r.headers.get("Content-Type") || "").startsWith("text/html") && !r.headers.get("Content-Disposition");

  class ActionError extends Error {
    constructor(p) { super(p.message); this.name = "ActionError"; this.status = p.status; this.fields = p.fields || {}; }
  }
  async function act(name, input = {}) {
    const { res, text } = await load("/do/" + encodeURIComponent(name), {
      method: "POST", body: JSON.stringify(input),
      headers: { "Content-Type": "application/json", Accept: "application/json" },
    });
    let data;
    try { data = JSON.parse(text); } catch { throw new ActionError({ status: res.status, message: text || "The app did not answer." }); }
    if (data.error) throw new ActionError(data.error);
    return data.result;
  }

  // ---- Change the page in place ----

  const keyOf = n => n.nodeType === 1 ? n.getAttribute("data-key") || n.id || "" : "";
  // The browser or the user changes these. The server does not know the state.
  const own = (n, name) => (name === "open" && /^(DETAILS|DIALOG)$/.test(n.nodeName)) || name === "data-mine" ||
    (name === "disabled" && n.closest("[data-show]")) || // showFields() sets it.
    (n.getAttribute("role") === "tab" && /^(aria-selected|tabindex)$/.test(name)) ||
    (n.getAttribute("role") === "tabpanel" && name === "hidden");

  // morph changes the old node until it is the same as the new node. It keeps
  // the focus, the scroll position and the text that the user typed.
  function morph(old, now) {
    if (old.nodeType !== now.nodeType || old.nodeName !== now.nodeName) {
      old.replaceWith(document.importNode(now, true));
      return;
    }
    if (old.nodeType !== 1) {
      if (old.data !== now.data) old.data = now.data;
      return;
    }
    if (old.id === "toasts") return addToasts(now);
    if (old.hasAttribute("data-mine")) return; // A mounted script owns it.
    // While the user types, only react() changes a result.
    if (!reacting && old.hasAttribute("data-react") && now.hasAttribute("data-react") && dirty.has(old.closest("form"))) return;
    if (now.hasAttribute("data-empty") && old.hasAttribute("data-part")) {
      old.setAttribute("data-old", ""); // Show the old content until the new content comes.
      return;
    }
    if (old.nodeName === "TIME" && old.getAttribute("datetime") === now.getAttribute("datetime")) return;
    for (const { name } of [...old.attributes]) {
      if (now.hasAttribute(name) || own(old, name)) continue;
      old.removeAttribute(name);
      if (name === "checked") old.checked = false;
    }
    for (const { name, value } of now.attributes) {
      if (old.getAttribute(name) === value || own(old, name)) continue;
      old.setAttribute(name, value);
      if (name === "checked") old.checked = true;
      if (name === "value" && old !== document.activeElement) old.value = value;
    }
    const keyed = new Map();
    for (const n of old.childNodes) if (keyOf(n)) keyed.set(keyOf(n), n);
    let at = old.firstChild;
    for (const want of [...now.childNodes]) {
      const key = keyOf(want);
      let have = null;
      if (key) have = keyed.get(key) || null;
      else {
        // Look ahead, so that a banner that goes away does not rebuild <main>.
        have = at;
        while (have && (keyOf(have) || have.nodeName !== want.nodeName)) have = have.nextSibling;
      }
      if (!have) {
        old.insertBefore(document.importNode(want, true), at);
        continue;
      }
      if (have === at) at = at.nextSibling;
      else old.insertBefore(have, at);
      keyed.delete(key);
      morph(have, want);
    }
    while (at) { const next = at.nextSibling; at.remove(); at = next; }
  }

  function show(html) {
    const doc = new DOMParser().parseFromString(html, "text/html");
    document.title = doc.title;
    morph(document.body, doc.body);
    settle();
  }

  // settle runs after each change of the page.
  function settle() {
    for (const t of $$("time[datetime]:not([title])")) {
      const d = new Date(t.dateTime);
      if (isNaN(d)) continue;
      t.title = t.textContent;
      t.textContent = d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
    }
    for (const t of $$(".tabs")) {
      const tabs = [...$$(":scope > [role=tablist] > [role=tab]", t)];
      pick(t, tabs.find(x => x.ariaSelected === "true") || tabs[0]);
    }
    for (const p of $$("[data-part][data-empty],[data-part][data-old]")) loadPart(p);
    showFields(document);
    for (const f of $$("form[data-reacts]")) if (dirty.has(f)) react(f);
    runMounts();
    connect();
  }

  async function loadPart(p) {
    if (p.loading) { p.again = true; return; }
    p.loading = true;
    p.again = false;
    const url = location.href;
    p.removeAttribute("data-old");
    try {
      const { res, text } = await load(url, { headers: { "Bothy-Part": p.dataset.part } });
      if (url !== location.href || !p.isConnected) return;
      if (res.status === 404 && !p.hasAttribute("data-empty")) return refresh(); // The page is different now.
      if (!res.ok || res.redirected) throw 0;
      morph(p, new DOMParser().parseFromString(text, "text/html").body.firstElementChild);
    } catch {
      if (!p.hasAttribute("data-empty")) return; // Keep the old content.
      const again = document.createElement("button");
      again.type = "button";
      again.textContent = "Try again";
      again.onclick = () => loadPart(p);
      p.replaceChildren("This part did not load. ", again);
      p.ariaBusy = null;
      return;
    } finally {
      p.loading = false;
      if (p.again) loadPart(p);
    }
    settle();
  }

  // ---- Forms that react ----

  const dirty = new WeakSet(), reactions = new WeakMap();

  // The CSS from the server hides a field. This function turns it off too, so
  // that the browser does not check or send it.
  function showFields(root) {
    for (const f of $$("form [data-show]", root)) {
      const off = getComputedStyle(f).display === "none";
      for (const i of $$("input,select,textarea", f)) i.disabled = off;
    }
  }

  // react sends the form, and the server calculates. Only the results change.
  async function react(form) {
    const turn = (reactions.get(form) || 0) + 1;
    reactions.set(form, turn);
    try {
      const { res, text } = await load(form.getAttribute("action"), {
        method: "POST", headers: { "Bothy-React": "1" }, body: new URLSearchParams(new FormData(form)),
      });
      if (!res.ok || turn !== reactions.get(form) || !form.isConnected) return;
      const doc = new DOMParser().parseFromString(text, "text/html");
      reacting = true;
      for (const now of $$("[data-react]", doc)) {
        const old = form.querySelector(`[data-field="${now.dataset.field}"]`);
        if (!old) continue;
        morph(old, now);
        const [a, b] = [old.querySelector("select"), now.querySelector("select")];
        if (a && b) a.value = b.value;
      }
    } catch { /* The server calculates again when the user saves. */ } finally { reacting = false; }
  }

  async function refresh() {
    if (document.body.hasAttribute("data-result")) return; // This page shows one time only.
    // A click or a form comes first. A live update must not cancel its answer.
    if (busy || acting) { again = true; return; }
    busy = true;
    const turn = ++latest, url = location.href;
    try {
      const { res, text } = await load(url, { headers: { "Bothy-Refresh": "1" } });
      if (turn === latest && url === location.href && isPage(res)) {
        if (res.redirected && res.url !== url) history.replaceState(null, "", res.url);
        show(text);
      }
    } catch { /* The stream connects again and repeats the signal. */ }
    busy = false;
    if (again && !acting) { again = false; refresh(); }
  }
  function acted() {
    if (!--acting && again) { again = false; refresh(); }
  }

  // go opens a page. If the answer is not a page of this app, the browser
  // opens it in the normal way.
  async function go(url, { push = true, search = false } = {}) {
    const turn = ++latest;
    url = new URL(url, location.href);
    acting++;
    try {
      const { res, text } = await load(url);
      if (turn !== latest) return;
      if (!isPage(res) || !text.includes("data-live=")) { location.href = url; return; }
      const at = new URL(res.url);
      at.hash = url.hash;
      if (search) history.replaceState(null, "", at);
      else if (push) history.pushState(null, "", at);
      const change = () => {
        for (const d of $$("dialog[open]")) d.close();
        show(text);
        if (search) return;
        const target = at.hash && document.getElementById(decodeURIComponent(at.hash.slice(1)));
        if (target) target.scrollIntoView(); else if (push) scrollTo(0, 0);
        document.getElementById("main").focus({ preventScroll: true }); // The screen reader starts here.
      };
      if (!search && document.startViewTransition && !still.matches) document.startViewTransition(change);
      else change();
    } catch { if (turn === latest) location.href = url; } finally { acted(); }
  }

  // ---- Stay up to date ----

  function connect() {
    const tokens = document.hidden ? [] : [...$$("[data-live]")].map(n => n.dataset.live).filter(Boolean);
    const id = tokens.map(t => t.slice(0, t.lastIndexOf("~"))).join();
    if (stream && id === streamID && stream.readyState !== EventSource.CLOSED) return;
    stream?.close();
    stream = null; streamID = id;
    if (!tokens.length) return;
    const from = [...$$("[data-live]")].filter(n => n.dataset.live);
    stream = new EventSource("/_bothy/live?" + tokens.map(t => "l=" + encodeURIComponent(t)).join("&"));
    stream.addEventListener("change", e => {
      const hit = e.data.split(",").map(i => from[i]);
      if (hit.every(n => n?.isConnected && n.hasAttribute("data-part"))) hit.forEach(loadPart);
      else refresh();
    });
  }

  // ---- Messages ----

  function toast(text) {
    const p = document.createElement("p");
    p.className = "toast";
    p.textContent = text;
    document.getElementById("toasts").append(p);
    hideLater(p);
  }
  function addToasts(box) { for (const p of box.children) toast(p.textContent); }
  function hideLater(p) {
    let timer;
    const start = () => { timer = setTimeout(() => p.remove(), 6000); };
    p.onpointerenter = () => clearTimeout(timer); // Wait while the user reads.
    p.onpointerleave = start;
    start();
  }

  // ---- Mounts ----

  const mounts = [], mounted = new Map();
  function runMounts() {
    for (const [el, ends] of mounted) if (!el.isConnected) { mounted.delete(el); ends.forEach(f => f?.()); }
    for (const m of mounts) for (const el of $$(m.selector)) {
      if (m.seen.has(el)) continue;
      m.seen.add(el);
      const end = m.fn(el);
      if (!mounted.has(el)) mounted.set(el, []);
      if (typeof end === "function") mounted.get(el).push(end);
    }
  }

  // ---- What the user does ----

  document.addEventListener("click", e => {
    const a = e.target.closest?.("a[href]");
    if (a && !e.defaultPrevented && e.button === 0 && !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) &&
        a.origin === location.origin && !a.target && !a.hasAttribute("download") && !a.hasAttribute("data-full")) {
      if (a.hash && a.pathname === location.pathname && a.search === location.search) return;
      e.preventDefault();
      go(a.href);
      return;
    }
    const b = e.target.closest?.("button");
    if (!b) return;
    if (b.role === "tab") pick(b.closest(".tabs"), b);
    // For browsers that do not know "command".
    const name = b.getAttribute("command");
    if (name && !("commandForElement" in HTMLButtonElement.prototype)) {
      const d = document.getElementById(b.getAttribute("commandfor"));
      if (name === "show-modal" && !d.open) d.showModal();
      if (name === "close") d.close();
    }
    const pop = b.closest("[popover]");
    if (pop && b.type !== "submit") pop.hidePopover();
  });

  function pick(box, tab) {
    if (!tab) return;
    for (const t of $$(":scope > [role=tablist] > [role=tab]", box)) {
      const on = t === tab;
      t.setAttribute("aria-selected", on);
      t.tabIndex = on ? 0 : -1;
      document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
    }
  }
  document.addEventListener("keydown", e => {
    if (e.target.role !== "tab") return;
    const all = [...e.target.parentElement.children], i = all.indexOf(e.target);
    const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: -1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const tab = all.at(to % all.length);
    pick(tab.closest(".tabs"), tab);
    tab.focus();
  });

  let typing;
  const waits = new WeakMap();
  document.addEventListener("input", e => {
    const form = e.target.form;
    if (!form) return;
    showFields(form);
    if (form.hasAttribute("data-reacts")) {
      dirty.add(form);
      clearTimeout(waits.get(form));
      waits.set(form, setTimeout(() => react(form), 250));
    }
    if (!form.hasAttribute("data-search")) return;
    clearTimeout(typing);
    typing = setTimeout(() => search(form), 250);
  });
  function search(form) {
    clearTimeout(typing);
    const q = new URLSearchParams(new FormData(form));
    for (const [k, v] of [...q]) if (!v) q.delete(k);
    const url = new URL(form.getAttribute("action"), location.href);
    url.search = q;
    return go(url, { search: true });
  }

  document.addEventListener("submit", async e => {
    const form = e.target;
    if (form.hasAttribute("data-search")) { e.preventDefault(); search(form); return; }
    if (!form.hasAttribute("data-bothy")) return;
    e.preventDefault();
    if (form.ariaBusy === "true") return;
    form.ariaBusy = "true";
    clearTimeout(waits.get(form));
    reactions.set(form, (reactions.get(form) || 0) + 1); // Ignore a late result.
    const turn = ++latest;
    acting++;
    try {
      const { res, text } = await load(form.getAttribute("action"), { method: "POST", body: new URLSearchParams(new FormData(form)) });
      form.ariaBusy = null;
      if (!isPage(res)) throw new Error(text);
      if (res.ok) {
        HTMLFormElement.prototype.reset.call(form); // A field can have the name "reset".
        form.closest("dialog")?.close();
        form.closest("[popover]")?.hidePopover();
        if (res.redirected && res.url !== location.href) { history.pushState(null, "", res.url); scrollTo(0, 0); }
      }
      dirty.delete(form);
      if (turn === latest) show(text); else refresh();
      if (!res.ok) dirty.add(form);
      if (!res.ok) (document.querySelector("[aria-invalid=true]") || form.querySelector("button"))?.focus();
      else if (!document.activeElement || document.activeElement === document.body) document.getElementById("main").focus({ preventScroll: true });
    } catch (err) {
      form.ariaBusy = null;
      let p = form.querySelector(".offline");
      if (!p) { p = document.createElement("p"); p.className = "error offline"; p.setAttribute("role", "alert"); form.append(p); }
      p.textContent = err instanceof TypeError ? "The app did not answer. Your text is still here. Try again." : err.message;
    } finally { acted(); }
  });

  let path = location.pathname + location.search;
  addEventListener("popstate", () => {
    const now = location.pathname + location.search;
    if (now !== path || !location.hash) go(location.href, { push: false });
    path = now;
  });
  document.addEventListener("visibilitychange", connect);

  window.bothy = Object.freeze({
    go, refresh, do: act, toast, ActionError,
    mount(selector, fn) { mounts.push({ selector, fn, seen: new WeakSet() }); runMounts(); },
  });
  $$("#toasts > p").forEach(hideLater);
  settle();
})();
