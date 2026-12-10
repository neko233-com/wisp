// Page logic: one form (installer / portable / CLI) at a time, every mirror
// probed once, the fastest reachable one wins. No framework, no build step,
// no third-party script.
(() => {
  const CACHE_KEY = "wisp.probe.v2";
  const CACHE_MS = 30 * 60 * 1000;
  const PROBE_BYTES = 64 * 1024;
  const PROBE_TIMEOUT = 6000;

  // Button wording per form; the file itself comes from sources.json. Each entry
  // is [i18n key, Chinese fallback] so a language switch can repaint it.
  const FORM_TEXT = {
    setup: ["ui.form.setup", "下载 Windows x64"],
    portable: ["ui.form.portable", "下载便携版"],
    cli: ["ui.form.cli", "下载 wisp.exe"],
  };

  const t = (key, fallback) =>
    window.WispI18N ? window.WispI18N.t(key, fallback) : fallback;

  const el = {
    pick: document.getElementById("source-pick"),
    status: document.getElementById("probe-status"),
    reprobe: document.getElementById("reprobe"),
    note: document.getElementById("mirror-note"),
    hashes: [document.getElementById("dl-hash"), document.getElementById("dl-hash-2")].filter(Boolean),
    heroSize: document.getElementById("hero-size"),
    tabs: [...document.querySelectorAll("#dl-tabs, #dl-tabs-2")],
    buttons: [
      { a: document.getElementById("dl-primary"), text: document.getElementById("dl-text") },
      { a: document.getElementById("dl-primary-2"), text: document.getElementById("dl-text-2") },
    ].filter((b) => b.a && b.text),
  };

  let manifest = null;
  let results = {}; // sourceId -> {ms, ok}
  let chosen = null; // manual override: {id}
  let form = "setup";

  const fmtMs = (ms) => (ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(2)} s`);

  async function loadManifest() {
    const res = await fetch("sources.json", { cache: "no-store" });
    if (!res.ok) throw new Error("sources.json " + res.status);
    return res.json();
  }

  // probe measures time-to-first-byte plus how long PROBE_BYTES actually takes.
  // A mirror that 404s or hangs is marked dead instead of silently winning.
  function probe(url) {
    return new Promise((resolve) => {
      const started = performance.now();
      const ctrl = new AbortController();
      const timer = setTimeout(() => {
        ctrl.abort();
        resolve({ ok: false, ms: PROBE_TIMEOUT });
      }, PROBE_TIMEOUT);

      fetch(url, {
        method: "GET",
        headers: { Range: `bytes=0-${PROBE_BYTES - 1}` },
        cache: "no-store",
        signal: ctrl.signal,
      })
        .then(async (res) => {
          clearTimeout(timer);
          if (!res.ok && res.status !== 206) {
            return resolve({ ok: false, ms: performance.now() - started });
          }
          // Read a slice of the body when the browser lets us; an opaque or
          // range-ignoring server still gives a usable timing once we abort.
          try {
            const reader = res.body && res.body.getReader();
            let got = 0;
            while (reader) {
              const { done, value } = await reader.read();
              if (done) break;
              got += value ? value.length : 0;
              if (got >= PROBE_BYTES) {
                try { ctrl.abort(); } catch (_) {}
                break;
              }
            }
          } catch (_) {
            /* body not readable: header timing is enough */
          }
          resolve({ ok: true, ms: performance.now() - started });
        })
        .catch(() => {
          clearTimeout(timer);
          resolve({ ok: false, ms: performance.now() - started });
        });
    });
  }

  async function probeAll(force) {
    if (!force) {
      const raw = sessionStorage.getItem(CACHE_KEY);
      if (raw) {
        try {
          const cached = JSON.parse(raw);
          if (Date.now() - cached.at < CACHE_MS) {
            results = cached.results;
            return;
          }
        } catch (_) {}
      }
    }

    // One probe per source is enough: a mirror that is fast for one file is fast
    // for all of them, and probing every form would download the payload thrice.
    const targets = [];
    const seen = new Set();
    for (const file of Object.values(manifest.files)) {
      for (const src of file.sources) {
        if (seen.has(src.id)) continue;
        seen.add(src.id);
        targets.push({ id: src.id, url: src.url });
      }
    }
    const measured = await Promise.all(
      targets.map(async (t) => ({ ...t, ...(await probe(t.url)) }))
    );

    results = {};
    for (const m of measured) {
      const cur = results[m.id];
      if (!cur || (m.ok && (!cur.ok || m.ms < cur.ms))) results[m.id] = { ok: m.ok, ms: m.ms };
    }
    sessionStorage.setItem(CACHE_KEY, JSON.stringify({ at: Date.now(), results }));
  }

  function bestSource() {
    let best = null;
    for (const [id, r] of Object.entries(results)) {
      if (!r.ok) continue;
      if (!best || r.ms < best.ms) best = { id, ms: r.ms };
    }
    return best;
  }

  function sourceById(id) {
    for (const file of Object.values(manifest.files)) {
      for (const src of file.sources) if (src.id === id) return src;
    }
    return null;
  }

  function currentSourceId() {
    const best = chosen || bestSource();
    return best ? best.id : null;
  }

  function paintDownload() {
    const file = manifest && manifest.files[form];
    if (!file) return;
    const id = currentSourceId();
    const src = id ? file.sources.find((s) => s.id === id) : null;
    const href = (src || file.sources[0]).url;

    for (const b of el.buttons) {
      b.a.setAttribute("href", href);
      b.a.setAttribute("download", file.name);
      const [key, fallback] = FORM_TEXT[form] || [];
      const label = key ? t(key, fallback) : file.label;
      b.text.textContent = `${label} · ${file.size}`;
    }

    for (const group of el.tabs) {
      for (const t of group.querySelectorAll("button")) {
        t.setAttribute("aria-selected", String(t.dataset.form === form));
      }
    }

    // The checksum is the same on both mirrors; printing it lets a download be
    // verified without trusting the page that served it.
    for (const node of el.hashes) {
      node.textContent = file.sha256 ? `sha256 ${file.sha256}` : "";
      node.title = file.sha256 || "";
    }
  }

  function paintStatus() {
    const ids = Object.keys(results);
    if (!ids.length) {
      el.status.textContent = t("ui.probing", "正在测速…");
      el.status.className = "probe";
      el.note.textContent = t(
        "ui.probing.note",
        "下载链接已经可用（默认指向 GitHub Releases）；测速完成后会切到最快的源。"
      );
      return;
    }

    const best = chosen || bestSource();
    if (!best) {
      el.status.textContent = t("ui.dead", "所有源都不可达，已回退 GitHub");
      el.status.className = "probe failed";
      el.note.textContent = t(
        "ui.dead.note",
        "探测没能完成（可能是网络或跨域限制）。链接仍然有效，指向 GitHub Releases。"
      );
      return;
    }
    const src = sourceById(best.id);
    el.status.textContent = `${t("ui.best", "最快")} ${src ? src.label : best.id} · ${fmtMs(best.ms)}`;
    el.status.className = "probe done";
    el.note.textContent = t(
      "ui.done.note",
      "测速方式：每个源探一次，读回前 64 KB 计时（不支持 Range 的源读到 64 KB 立即断开）；结果只缓存在本机 30 分钟。换源不改变文件。"
    );
  }

  function paintPicker() {
    if (!el.pick) return;
    const best = bestSource();
    const ids = [
      ...new Set(Object.values(manifest.files).flatMap((f) => f.sources.map((s) => s.id))),
    ];
    el.pick.textContent = "";
    for (const id of ids) {
      const src = sourceById(id);
      const opt = document.createElement("option");
      opt.value = id;
      const r = results[id];
      const label = src ? src.label : id;
      opt.textContent =
        best && best.id === id
          ? `${label}${t("ui.opt.best", "（最快）")}`
          : r && !r.ok
            ? `${label}${t("ui.opt.dead", "（不可达）")}`
            : label;
      el.pick.append(opt);
    }
    const active = currentSourceId();
    if (active) el.pick.value = active;
  }

  function paint() {
    paintDownload();
    paintPicker();
    paintStatus();
  }

  async function run(force) {
    try {
      if (!manifest) manifest = await loadManifest();
      if (el.heroSize && manifest.files.setup) el.heroSize.textContent = manifest.files.setup.size;
      // Paint before measuring: the default source is a working link, and a
      // grey "正在测速…" with no button would look broken.
      paint();
      await probeAll(force);
      paint();
    } catch (err) {
      el.status.textContent = t("ui.manifestFail", "清单加载失败：") + err.message;
      el.status.className = "probe failed";
    }
  }

  // The language switch rewrites static copy itself; dynamic strings like the
  // button size and the probe line have to be rebuilt here.
  document.addEventListener("wisp:lang", () => {
    if (manifest) paint();
  });

  for (const group of el.tabs) {
    group.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-form]");
      if (!btn) return;
      form = btn.dataset.form;
      paint();
    });
  }

  if (el.pick) {
    el.pick.addEventListener("change", () => {
      const src = sourceById(el.pick.value);
      chosen = src ? { id: src.id } : null;
      paint();
    });
  }

  if (el.reprobe) {
    el.reprobe.addEventListener("click", () => {
      sessionStorage.removeItem(CACHE_KEY);
      chosen = null;
      run(true);
    });
  }

  run(false);
})();

// Copy buttons: copy the code block above the button, no clipboard polyfill.
(() => {
  for (const btn of document.querySelectorAll(".cmd .copy")) {
    btn.addEventListener("click", async () => {
      const cmd = btn.closest(".cmd");
      const code = cmd && cmd.querySelector("code");
      if (!code) return;
      const text = code.innerText;
      try {
        await navigator.clipboard.writeText(text);
      } catch (_) {
        const ta = document.createElement("textarea");
        ta.value = text;
        document.body.append(ta);
        ta.select();
        try { document.execCommand("copy"); } catch (_) {}
        ta.remove();
      }
      const old = btn.textContent;
      btn.textContent = window.WispI18N
        ? window.WispI18N.t("ui.copied", "已复制")
        : "已复制";
      setTimeout(() => { btn.textContent = old; }, 1400);
    });
  }
})();

// Demo player: one audio element, so starting a second track stops the first.
(() => {
  const tracks = [...document.querySelectorAll(".track")];
  if (!tracks.length) return;

  const audio = new Audio();
  audio.preload = "none";
  let current = null;

  const mmss = (s) => {
    if (!isFinite(s)) return "0:00";
    const m = Math.floor(s / 60);
    const sec = Math.floor(s % 60);
    return `${m}:${sec < 10 ? "0" : ""}${sec}`;
  };

  function paint() {
    for (const t of tracks) {
      const on = t === current;
      t.classList.toggle("on", on);
      t.querySelector(".play span").textContent = on && !audio.paused ? "❚❚" : "▶";
      const bar = t.querySelector(".t-bar span");
      const time = t.querySelector(".t-time");
      if (on) {
        const d = audio.duration || 0;
        bar.style.width = d ? `${(audio.currentTime / d) * 100}%` : "0%";
        time.textContent = mmss(audio.currentTime);
      } else {
        bar.style.width = "0%";
        time.textContent = "0:00";
      }
    }
  }

  function stop() {
    audio.pause();
    audio.removeAttribute("src");
    audio.load();
    current = null;
    paint();
  }

  for (const t of tracks) {
    t.querySelector(".play").addEventListener("click", () => {
      if (t === current) {
        if (audio.paused) audio.play().catch(() => {});
        else audio.pause();
        paint();
        return;
      }
      if (current) stop();
      current = t;
      audio.src = t.dataset.src;
      audio.play().catch(() => {
        if (current === t) stop();
      });
      paint();
    });

    t.querySelector(".t-bar").addEventListener("click", (e) => {
      if (t !== current || !audio.duration) return;
      const rect = e.currentTarget.getBoundingClientRect();
      audio.currentTime = ((e.clientX - rect.left) / rect.width) * audio.duration;
      paint();
    });
  }

  audio.addEventListener("timeupdate", paint);
  audio.addEventListener("play", paint);
  audio.addEventListener("pause", paint);
  audio.addEventListener("ended", () => {
    audio.currentTime = 0;
    paint();
  });
})();
