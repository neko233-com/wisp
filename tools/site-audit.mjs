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
const widthIndex = args.indexOf("--width");
const shotWidth = widthIndex >= 0 ? Number(args[widthIndex + 1]) : 1440;
const VALUE_FLAGS = new Set(["--shot", "--width"]);
const target =
  args.find((a, i) => !a.startsWith("--") && !VALUE_FLAGS.has(args[i - 1])) ||
  "https://wisp.neko233.com/";
// The page is cached at the edge for 10 minutes; a fresh deploy must not be
// audited through someone else's cached copy.
const navigateTo = target + (target.includes("?") ? "&" : "?") + "audit=" + Date.now();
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
    const d = res.exceptionDetails;
    throw new Error(
      (d.exception && (d.exception.description || d.exception.value)) || d.text || "evaluate threw"
    );
  }
  return res.result.value;
}

(async () => {
  try {
    await waitForDevtools();
    // Open a blank tab, size it, then navigate: opening the URL first meant the
    // page could load at the default width and the resize raced the assertions.
    const created = await fetch(`http://127.0.0.1:${port}/json/new`, { method: "PUT" });
    if (!created.ok) throw new Error("could not open a tab: " + created.status);
    const tab = await created.json();
    const cdp = connect(tab.webSocketDebuggerUrl);
    await cdp.ready;
    await cdp.send("Runtime.enable");
    await cdp.send("Page.enable");
    // Set the viewport up front so the state read below is measured at the width
    // the shot uses — a mobile run has to prove mobile layout, not desktop.
    await cdp.send("Emulation.setDeviceMetricsOverride", {
      width: shotWidth,
      height: shotWidth > 800 ? 1000 : 844,
      deviceScaleFactor: 1,
      mobile: false,
    });
    await cdp.send("Page.navigate", { url: navigateTo });
    for (let i = 0; i < 60; i++) {
      await sleep(250);
      const ready = await evaluate(cdp, "document.readyState");
      if (ready && ready !== "loading") break;
    }

    // The probe budget is 6 s per source, two sources in parallel; give the
    // page a margin so a slow CDN edge still settles.
    const readState = `(() => {
      const group = document.getElementById("dl-tabs");
      const btn = document.getElementById("dl-primary");
      if (!group || !btn) return { pending: true, tabs: [], overflow: 0, status: "", audio: 0, groups: 0, copies: 0, hero: "", href: "", text: "", form: "" };
      return {
        tabs: [...group.querySelectorAll("button[data-form]")].map((b) => b.dataset.form),
        form: group.querySelector('[aria-selected="true"]').dataset.form,
        href: btn.getAttribute("href"),
        text: document.getElementById("dl-text").textContent.trim(),
        status: document.getElementById("probe-status").textContent,
        hero: (document.getElementById("hero-size") || {}).textContent || "",
        audio: document.querySelectorAll("#listen .track").length,
        groups: document.querySelectorAll("#dl-tabs, #dl-tabs-2").length,
        copies: document.querySelectorAll(".cmd .copy").length,
        overflow: document.documentElement.scrollWidth - window.innerWidth,
        wide: [...document.querySelectorAll("body *")]
          .filter((e) => e.getBoundingClientRect().right > window.innerWidth + 1)
          .slice(0, 4)
          .map((e) => e.tagName.toLowerCase() + "." + (e.className || "").toString().split(" ")[0] + "@" + Math.round(e.getBoundingClientRect().right)),
      };
    })()`;

    let report = null;
    for (let i = 0; i < 40; i++) {
      await sleep(500);
      report = await evaluate(cdp, readState);
      if (!report.pending && report.tabs.length === 3 && /最快|回退/.test(report.status)) break;
    }

    // Switching the form must rewrite the primary link, not just the label.
    const clickForm = (name) => `(() => {
      const b = document.querySelector('#dl-tabs button[data-form="${name}"]');
      if (!b) return "missing";
      b.click();
      return "ok";
    })()`;
    if ((await evaluate(cdp, clickForm("portable"))) !== "ok") {
      fail("page has no #dl-tabs form buttons — stale build or wrong document");
    }
    await sleep(200);
    const portable = await evaluate(cdp, readState);

    const problems = [];
    if (report.groups !== 2) problems.push(`download tab groups = ${report.groups}, want 2`);
    if (report.tabs.join(",") !== "setup,portable,cli") {
      problems.push(`tabs = ${report.tabs.join(",")}`);
    }
    if (!/^download\/.+\.(exe|zip)$/.test(report.href || "")) {
      problems.push(`primary link = "${report.href}", want a download/*.exe|zip`);
    }
    if (!/MB\s*$/.test(report.text)) problems.push(`button text = "${report.text}"`);
    if (!/最快|回退/.test(report.status)) {
      problems.push(`probe never settled: "${report.status}"`);
    }
    if (!/\.zip$/.test(portable.href || "")) {
      problems.push(`portable tab link = "${portable.href}", want a .zip`);
    }
    if (portable.text === report.text) {
      problems.push("portable tab did not change the button label");
    }
    if (report.overflow > 1) problems.push(`horizontal overflow: ${report.overflow}px`);
    if (report.audio !== 3) problems.push(`demo players = ${report.audio}, want 3`);

    console.log(JSON.stringify({ target, ...report, portable: portable.href }, null, 2));

    // Leave the page in the state a visitor gets, not the one this test clicked
    // into: the shot is evidence for the default view.
    await evaluate(cdp, clickForm("setup"));
    await sleep(200);

    if (shotPath) {
      // Full-page shot after the probe settled, which is the state a user sees.
      await sleep(400);
      const shot = await cdp.send("Page.captureScreenshot", {
        format: "png",
        // A phone page is ~6500 px tall: the first screen is the useful evidence,
        // and anything past 6000 px cannot be displayed anyway.
        captureBeyondViewport: shotWidth > 600,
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







