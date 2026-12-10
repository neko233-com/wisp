// Bilingual copy. The markup ships Chinese; English lives here. Nodes that need
// translating carry data-i18n="key". Switching back to Chinese restores the
// original innerHTML captured on first paint, so there is no second dictionary
// to keep in sync and a missing key degrades to the Chinese text, never blank.
(() => {
  const STORE_KEY = "wisp.lang";
  const originals = new WeakMap();

  const EN = {
    "nav.views": "Views",
    "nav.listen": "Listen",
    "nav.agent": "Agent",
    "nav.library": "Library",
    "nav.formats": "Formats",

    "hero.eyebrow": "Wisp · an agent-native audio workstation",
    "hero.title": "Same project,<br>human or agent.",
    "hero.lede":
      "Timeline, mixer, MIDI, plugin catalog, offline render. The difference is that every action is also a command: the window, the HTTP bridge and the <code>wisp</code> CLI run the same code and share the same undo stack.",

    "dl.tab.setup": "Installer",
    "dl.tab.portable": "Portable",
    "dl.tab.cli": "Agent CLI",
    "dl.download": "Download for Windows x64",
    "dl.all": "All versions and files",
    "dl.probing": "Measuring…",
    "dl.source": "Download source",
    "dl.form": "Download format",
    "dl.reprobe": "Re-measure",
    "dl.mirror":
      "Each mirror is probed once and the first 64 KB is timed. Results live in this browser for 30 minutes.",

    "hero.cmdHead": "Two commands to your first bounce",
    "hero.copy": "Copy",
    "hero.fine":
      "Windows amd64 · no 32-bit build · pure Go, CGO_ENABLED=0 · no cgo, no DLLs, no shared-library plugins · installer",

    "shot.arrange":
      "Arrange — captured on Windows. The UI is drawn straight on the GPU; there is no WebView.",

    "views.kicker": "Views",
    "views.h2": "Three views, one state",
    "views.sub":
      "The mixer does not copy the project, and tracks do not copy clips. Every frame rebuilds from the same snapshot, so switching views keeps your selection and your playhead.",
    "views.mixer": "Mixer — long-throw faders, 0/-6/-12/-24 marks, twin meters",
    "views.library": "Library — external CC0 packs, synced on demand",

    "listen.kicker": "Listen",
    "listen.h2": "Hear three projects first",
    "listen.sub":
      "Three bundled projects, all rendered offline by the built-in engine. These are 14-second mono excerpts; the full projects ship in the release.",
    "listen.meta1": "124 BPM · synth lead · GM drums · delay + tape",
    "listen.meta2": "128 BPM · low-end groove · compressed + limited bus",
    "listen.meta3": "76 BPM · pads · Freeverb hall · volume automation",

    "agent.kicker": "Agent",
    "agent.h2": "Beyond the window, two entries",
    "agent.sub":
      "The first entry is the window itself — it calls the same commands. The other two skip the UI: the bridge and the CLI. Every command is a method on <code>session</code>, and what an agent changes lands on the same undo stack you do, so Ctrl+Z still works.",
    "agent.bridge": "HTTP bridge",
    "agent.bridge.tag": "window runtime",
    "agent.bridge.body":
      "On launch it writes <code>%AppData%\\Wisp\\agent.json</code> (url / token / pid), listens on loopback only and requires a bearer token.",
    "agent.bridge.fine":
      "<code>project.render</code> returns immediately and renders a snapshot in the background; neither the UI nor the agent blocks.",
    "agent.cli": "headless CLI",
    "agent.cli.tag": "no window needed",
    "agent.cli.body": "One exe. Drop it anywhere and drive projects:",
    "agent.cli.fine":
      "Exit codes 0 / 1 / 2 (ok / failed / usage), <code>--json</code> for machines.",

    "library.kicker": "Library",
    "library.h2": "No samples in the binary",
    "library.sub":
      "Samples live in a separate public repo, <a href=\"https://github.com/neko233-com/wisp-open-library\" target=\"_blank\" rel=\"noopener\">wisp-open-library</a>: fetched on demand, SHA-256 verified, no submodule, never bundled into the installer.",
    "library.pack1": "kick / snare / closed + open hat / clap / rim",
    "library.pack2": "sub / reese / pluck / growl",
    "library.pack3": "air / dark / glass, 4-second loops",
    "library.pack4": "riser / impact / reverse noise / vinyl",
    "library.cmd": "Sync once, then use them in Library",

    "formats.kicker": "Formats",
    "formats.h2": "It reads other people's projects",
    "formats.sub":
      "A failed conversion errors out; it never writes a file that merely looks right. Ableton is import-only — we will not write a set that references devices you do not have.",
    "formats.th.format": "Format",
    "formats.th.in": "Import",
    "formats.th.out": "Export",
    "formats.th.cover": "Coverage",
    "formats.yes": "Yes",
    "formats.no": "No",
    "formats.wisp": "native, full fidelity",
    "formats.rpp": "REAPER: tempo, track names, volume/pan, clips, MIDI, WAVE references",
    "formats.mid": "SMF type 1, tempo and track-name meta",
    "formats.als": "Ableton: gzip + XML, tolerates invalid UTF-8",
    "formats.wav": "24-bit render output, sample import",

    "why.kicker": "Approach",
    "why.h2": "It is not a DAW with AI bolted on",
    "why.c1.h": "One document, one code path",
    "why.c1.p":
      "Window, bridge and CLI all drive the same <code>session.Session</code>. What an agent changes lands on the same undo stack as what you change; there is no “AI copy” of your project.",
    "why.c2.h": "Pure Go, cgo = 0",
    "why.c2.p":
      "No C toolchain, no shared-library plugin loader. Subprocess plugins speak JSON lines, so a crash takes one plugin down instead of the host.",
    "why.c3.h": "Silent subprocesses",
    "why.c3.p":
      "Every child carries <code>CREATE_NO_WINDOW</code>. Loading a plugin never flashes a console window — that is a hard rule, with tests guarding it.",
    "why.c4.h": "Project interop",
    "why.c4.p":
      "Read Reaper <code>.rpp</code>, read and write MIDI <code>.mid</code>, import Ableton <code>.als</code>. A failed conversion errors out instead of writing something that looks right.",
    "why.c5.h": "A real signal chain",
    "why.c5.p":
      "48 kHz float graph, EQ / comp / limiter / tape / chorus / delay / reverb, buses and volume automation. The three demos must render peaks between 0.05 and 1.0; silence is a bug.",
    "why.c6.h": "A verifiable build",
    "why.c6.p":
      "<code>tools/checks.ps1</code> runs the cgo assertion, build, vet, test and the MyGo frame-lifecycle check in one go. It is the release gate.",

    "end.kicker": "Start",
    "end.h2": "Install one and open a project",
    "end.fine":
      "Free · 0.4.5 · Windows amd64 · UI and engine share one codebase; cross-platform by design, verified on Windows only",

    "foot.src": "Source",
    "foot.lib": "Library",
    "foot.rules": "Dev rules",
    "foot.rel": "Releases",

    // Strings the page builds at runtime (app.js).
    "ui.form.setup": "Download for Windows x64",
    "ui.form.portable": "Download portable zip",
    "ui.form.cli": "Download wisp.exe",
    "ui.copied": "Copied",
    "ui.probing": "Measuring…",
    "ui.probing.note":
      "Links already work (they point at GitHub Releases); the fastest mirror is picked once measuring finishes.",
    "ui.dead": "No mirror answered, falling back to GitHub",
    "ui.dead.note":
      "The probe could not complete (network or CORS). The link still works and points at GitHub Releases.",
    "ui.best": "Fastest",
    "ui.done.note":
      "Each mirror is probed once and the first 64 KB is timed (a mirror that ignores Range is cut off at 64 KB); results live in this browser for 30 minutes. Switching mirrors never changes the file.",
    "ui.opt.best": " (fastest)",
    "ui.opt.dead": " (unreachable)",
    "ui.manifestFail": "Could not load the manifest: ",
  };

  let lang = "zh";

  function collect() {
    for (const node of document.querySelectorAll("[data-i18n]")) {
      if (!originals.has(node)) originals.set(node, node.innerHTML);
    }
  }

  // t() is for text the script composes; a missing English string falls back to
  // the Chinese source the caller passes in.
  function t(key, fallback) {
    return lang === "en" && EN[key] ? EN[key] : fallback;
  }

  function apply(next) {
    lang = next === "en" ? "en" : "zh";
    collect();
    for (const node of document.querySelectorAll("[data-i18n]")) {
      const key = node.getAttribute("data-i18n");
      const zh = originals.get(node);
      const en = EN[key];
      node.innerHTML = lang === "en" && en ? en : zh;
    }
    for (const node of document.querySelectorAll("[data-i18n-aria]")) {
      const key = node.getAttribute("data-i18n-aria");
      if (!node.dataset.zhAria) node.dataset.zhAria = node.getAttribute("aria-label") || "";
      node.setAttribute(
        "aria-label",
        lang === "en" && EN[key] ? EN[key] : node.dataset.zhAria
      );
    }
    document.documentElement.lang = lang === "en" ? "en" : "zh-CN";

    const title = document.querySelector("title");
    if (title) {
      if (!title.dataset.zh) title.dataset.zh = title.textContent;
      title.textContent =
        lang === "en" ? "Wisp — an agent-native audio workstation" : title.dataset.zh;
    }
    const desc = document.querySelector('meta[name="description"]');
    if (desc) {
      if (!desc.dataset.zh) desc.dataset.zh = desc.content;
      desc.content =
        lang === "en"
          ? "Wisp is an audio workstation built like Reaper, not wrapped in one: Go engine, MyGo native GPU UI. Timeline, mixer, MIDI, plugin catalog, offline render — and every action is also a command. Windows amd64."
          : desc.dataset.zh;
    }

    // One button, offering the other language.
    for (const btn of document.querySelectorAll("[data-lang-btn]")) {
      btn.textContent = lang === "en" ? "中文" : "EN";
      btn.setAttribute("aria-label", lang === "en" ? "切换到中文" : "Switch to English");
      btn.setAttribute("lang", lang === "en" ? "zh-CN" : "en");
    }

    try {
      localStorage.setItem(STORE_KEY, lang);
    } catch (_) {}

    window.WispLang = lang;
    document.dispatchEvent(new CustomEvent("wisp:lang", { detail: { lang } }));
  }

  window.WispI18N = { apply, t, get lang() { return lang; } };

  function start() {
    let saved = null;
    try {
      saved = localStorage.getItem(STORE_KEY);
    } catch (_) {}
    const nav = (navigator.language || "zh").toLowerCase();
    const initial = saved || (nav.startsWith("zh") ? "zh" : "en");
    apply(initial);

    for (const btn of document.querySelectorAll("[data-lang-btn]")) {
      btn.addEventListener("click", () => apply(lang === "en" ? "zh" : "en"));
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();



