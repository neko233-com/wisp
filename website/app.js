// Download page logic: build the file list from sources.json, measure every
// mirror, and hand the user the fastest reachable one. No framework, no build
// step, no third-party script.
(() => {
  const CACHE_KEY = "wisp.probe.v1";
  const CACHE_MS = 30 * 60 * 1000;
  const PROBE_BYTES = 64 * 1024;

  const el = {
    files: document.getElementById("files"),
    pick: document.getElementById("source-pick"),
    status: document.getElementById("probe-status"),
    reprobe: document.getElementById("reprobe"),
    note: document.getElementById("mirror-note"),
  };

  let manifest = null;
  let results = {}; // sourceId -> {ms, ok}
  let chosen = null;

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
        resolve({ ok: false, ms: 15000 });
      }, 6000);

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
          // Read a slice of the body when the browser lets us; an opaque/blocked
          // body still gives a usable header timing.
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
    el.status.textContent = "正在测速…";
    el.status.className = "probe";

    // One probe per source is enough: a mirror that is fast for one file is fast
    // for all of them, and probing every file would download the payload twice.
    const targets = [];
    const seen = new Set();
    for (const [key, file] of Object.entries(manifest.files)) {
      for (const src of file.sources) {
        if (seen.has(src.id)) continue;
        seen.add(src.id);
        targets.push({ key, id: src.id, url: src.url });
      }
    }
    const measured = await Promise.all(
      targets.map(async (t) => ({ ...t, ...(await probe(t.url)) }))
    );

    results = {};
    for (const m of measured) {
      // Keep the best timing per source id (a source that is fastest for one
      // file is fastest for all of them).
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

  function render() {
    const best = chosen || bestSource() || sourceById("github");
    const bestId = best ? best.id : "github";

    el.files.textContent = "";
    for (const [key, file] of Object.entries(manifest.files)) {
      const src = file.sources.find((s) => s.id === bestId) || file.sources[0];
      const row = document.createElement("div");
      row.className = "file";

      const info = document.createElement("div");
      const label = document.createElement("div");
      label.className = "f-label";
      label.textContent = file.label;
      const meta = document.createElement("div");
      meta.className = "f-meta";
      meta.textContent = file.note;
      info.append(label, meta);

      const size = document.createElement("div");
      size.className = "f-size";
      size.textContent = file.size;

      const link = document.createElement("a");
      link.className = "btn primary";
      link.href = src.url;
      link.setAttribute("download", file.name);
      link.textContent = "下载";

      const srcTag = document.createElement("div");
      const r = results[src.id];
      const isBest = src.id === bestId && (!r || r.ok);
      srcTag.className = "f-src" + (isBest ? " best" : r && !r.ok ? " slow" : "");
      srcTag.textContent = r ? (r.ok ? `${src.label} · ${fmtMs(r.ms)}` : `${src.label} · 不可达`) : src.label;

      row.append(info, size, srcTag, link);
      el.files.append(row);
    }

    updateStatus();
  }

  function updateStatus() {
    // Before the first probe returns there is no verdict yet; keep the list
    // usable and say we are still measuring.
    if (!Object.keys(results).length) {
      el.status.textContent = "正在测速…";
      el.status.className = "probe";
      el.note.textContent =
        "下载链接已经可用（默认指向 GitHub Releases）；测速完成后会自动切到最快的源。";
      return;
    }
    const best = chosen || bestSource();
    if (!best) {
      el.status.textContent = "未测到可用源，已回退 GitHub";
      el.status.className = "probe failed";
      el.note.textContent =
        "所有源都没能完成探测（可能是网络或跨域限制）。下载仍然可用，指向 GitHub Releases。";
      return;
    }
    const src = sourceById(best.id);
    el.status.textContent = `最快：${src ? src.label : best.id} · ${fmtMs(best.ms)}`;
    el.status.className = "probe done";
    el.note.textContent =
      "测速方式：每个源发一次 Range 请求，读回前 64 KB 计时（不支持 Range 的源读到 64 KB 立即断开）；结果只缓存在本机 30 分钟。切换源不会影响文件内容。";
  }

  function renderPicker() {
    el.pick.textContent = "";
    const best = bestSource();
    const ids = [...new Set(Object.values(manifest.files).flatMap((f) => f.sources.map((s) => s.id)))];
    for (const id of ids) {
      const src = sourceById(id);
      const opt = document.createElement("option");
      opt.value = id;
      const r = results[id];
      const label = src ? src.label : id;
      opt.textContent = best && best.id === id ? `${label}（最快）` : r && !r.ok ? `${label}（不可达）` : label;
      el.pick.append(opt);
    }
    el.pick.value = chosen ? chosen.id : best ? best.id : "github";
  }

  async function run(force) {
    try {
      if (!manifest) manifest = await loadManifest();
      // The hero repeats the installer size; sources.json is the only place it
      // is written, so read it instead of trusting a hard-coded number.
      const heroSize = document.getElementById("hero-size");
      if (heroSize && manifest.files.setup) heroSize.textContent = manifest.files.setup.size;
      // Paint the list before measuring: a blank download area while the probe
      // runs looks broken, and the default source is always a working link.
      renderPicker();
      render();
      await probeAll(force);
      renderPicker();
      render();
    } catch (err) {
      el.status.textContent = "清单加载失败：" + err.message;
      el.status.className = "probe failed";
    }
  }

  el.pick.addEventListener("change", () => {
    const src = sourceById(el.pick.value);
    const r = results[el.pick.value];
    chosen = src ? { id: src.id, ms: r ? r.ms : 0 } : null;
    render();
    renderPicker();
  });

  el.reprobe.addEventListener("click", () => {
    sessionStorage.removeItem(CACHE_KEY);
    run(true);
  });

  run(false);
})();

// Demo player: one audio element, so starting a second track stops the first.
// Nothing loads until a track is clicked (preload=none is implied by no src).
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
      const span = t.querySelector(".play span");
      span.textContent = on && !audio.paused ? "❚❚" : "▶";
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
        // Autoplay refused or the file is missing: leave the row idle.
        if (current === t) stop();
      });
      paint();
    });

    // Clicking the bar seeks; without this the strip is decoration.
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
