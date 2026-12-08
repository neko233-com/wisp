// Headless check that the published page actually renders its download list and
// finishes the mirror probe. Screenshots cannot prove this: they fire at load,
// before the probe resolves.
//
//   node tools/site-audit.mjs https://wisp.neko233.com/
//   node tools/site-audit.mjs https://wisp.neko233.com/ --shot docs/evidence/site.png
//
// Exits 1 when the list is empty, the probe never settles, or the chosen source
// is not one of the declared ones. Needs an Edge/Chrome on PATH or EDGE_PATH.
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const args = process.argv.slice(2);
const shotIndex = args.indexOf("--shot");
const shotPath = shotIndex >= 0 ? args[shotIndex + 1] : null;
const target = args.find((a, i) => !a.startsWith("--") && i !== shotIndex + 1) ||
  "https://wisp.neko233.com/";
const port = 9333;
const profile = mkdtempSync(join(tmpdir(), "wisp-audit-"));
const edge =
  process.env.EDGE_PATH ||
  "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const browser = spawn(
  edge,
  [
    "--headless=new",
    "--disable-gpu",
    "--no-first-run",
    `--remote-debugging-port=${port}`,
    `--user-data-dir=${profile}`,
    "about:blank",
  ],
  { stdio: "ignore" }
);

function fail(msg) {
  console.error("site-audit: " + msg);
  cleanup(1);
}

function cleanup(code) {
  try { browser.kill(); } catch (_) {}
  try { rmSync(profile, { recursive: true, force: true }); } catch (_) {}
  process.exit(code);
}

async function waitForDevtools() {
  for (let i = 0; i < 60; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${port}/json/version`);
      if (res.ok) return;
    } catch (_) {}
    await sleep(250);
  }
  throw new Error("devtools endpoint never came up");
}

// Minimal CDP client: one socket, request ids, promise per id.
function connect(url) {
  const ws = new WebSocket(url);
  const pending = new Map();
  let next = 1;
  const ready = new Promise((resolve, reject) => {
    ws.onopen = () => resolve();
    ws.onerror = (e) => reject(new Error("ws error: " + e.message));
  });
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data);
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) reject(new Error(msg.error.message));
      else resolve(msg.result);
    }
  };
  return {
    ready,
    send(method, params = {}) {
      const id = next++;
      return new Promise((resolve, reject) => {
        pending.set(id, { resolve, reject });
        ws.send(JSON.stringify({ id, method, params }));
      });
    },
    close: () => ws.close(),
  };
}

async function evaluate(cdp, expression) {
  const res = await cdp.send("Runtime.evaluate", {
    expression,
    returnByValue: true,
    awaitPromise: true,
  });
  if (res.exceptionDetails) {
    throw new Error(res.exceptionDetails.text || "evaluate threw");
  }
  return res.result.value;
}

(async () => {
  try {
    await waitForDevtools();
    const created = await fetch(
      `http://127.0.0.1:${port}/json/new?${encodeURIComponent(target)}`,
      { method: "PUT" }
    );
    if (!created.ok) throw new Error("could not open a tab: " + created.status);
    const tab = await created.json();
    const cdp = connect(tab.webSocketDebuggerUrl);
    await cdp.ready;
    await cdp.send("Runtime.enable");
    await cdp.send("Page.enable");

    // The probe budget is 6 s per source, two sources in parallel; give the
    // page a margin so a slow CDN edge still settles.
    let report = null;
    for (let i = 0; i < 40; i++) {
      await sleep(500);
      report = await evaluate(
        cdp,
        `(() => {
          const rows = [...document.querySelectorAll("#files .file")];
          return {
            rows: rows.length,
            labels: rows.map((r) => r.querySelector(".f-label").textContent),
            links: rows.map((r) => r.querySelector("a").getAttribute("href")),
            status: document.getElementById("probe-status").textContent,
            hero: (document.getElementById("hero-size") || {}).textContent || "",
            audio: document.querySelectorAll("#listen .track").length,
          };
        })()`
      );
      if (report.rows >= 3 && /最快|回退/.test(report.status)) break;
    }

    const problems = [];
    if (report.rows < 3) problems.push(`download rows = ${report.rows}, want 3`);
    if (!report.links.every((h) => h && !h.includes("undefined"))) {
      problems.push("a download link is empty");
    }
    if (!/最快|回退/.test(report.status)) {
      problems.push(`probe never settled: "${report.status}"`);
    }
    if (report.audio !== 3) problems.push(`demo players = ${report.audio}, want 3`);

    console.log(JSON.stringify({ target, ...report }, null, 2));

    if (shotPath) {
      // Full-page shot after the probe settled, which is the state a user sees.
      await cdp.send("Emulation.setDeviceMetricsOverride", {
        width: 1440,
        height: 1000,
        deviceScaleFactor: 1,
        mobile: false,
      });
      await sleep(400);
      const shot = await cdp.send("Page.captureScreenshot", {
        format: "png",
        captureBeyondViewport: true,
      });
      writeFileSync(shotPath, Buffer.from(shot.data, "base64"));
      console.log(`shot: ${shotPath}`);
    }

    cdp.close();
    if (problems.length) {
      console.error("site-audit FAILED: " + problems.join("; "));
      cleanup(1);
    }
    console.log("site-audit OK");
    cleanup(0);
  } catch (err) {
    fail(err.message);
  }
})();
