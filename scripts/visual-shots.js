// crush-web 视觉目检截图:多页面 × 多主题 × 双视口,产物在 tmp/shots/。
// 前置:crush server 在 127.0.0.1:18730,crush-web dev 实例在 127.0.0.1:8080。
// 运行:NODE_PATH=$(npm root -g) node scripts/visual-shots.js
const { chromium } = require("playwright");

const BASE = process.env.CRUSH_WEB_URL || "http://127.0.0.1:8080";
const WS = process.env.SHOT_WS || ""; // workspace id;空则从 server API 取 path 以 \crush 结尾的
const API = process.env.CRUSH_API_URL || "http://127.0.0.1:18730";
// Basic Auth(crush-web 默认开启):CRUSH_WEB_AUTH="user:password"
const AUTH = process.env.CRUSH_WEB_AUTH || "";
// 输出目录:默认 tmp/shots,README 截图用 SHOT_DIR=docs/screenshots
const OUT_DIR = process.env.SHOT_DIR || "tmp/shots";
// 只跑指定 job(逗号分隔 job name),空 = 全部
const ONLY = (process.env.SHOT_ONLY || "").split(",").filter(Boolean);

async function resolveTargets() {
  const r = await fetch(API + "/v1/workspaces");
  const wss = await r.json();
  const ws = WS || (wss.find((w) => w.path.endsWith("\\crush")) || wss[0]).id;
  const sr = await fetch(`${API}/v1/workspaces/${ws}/sessions`);
  const ss = (await sr.json()).sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));
  const withMsg = ss.find((s) => (s.message_count || 0) > 10) || ss[0];
  const empty = ss.find((s) => !(s.message_count > 0)) || ss[ss.length - 1];
  return { ws, msg: withMsg.id, empty: empty.id };
}

async function shot(browser, job) {
  const ctx = await browser.newContext({
    viewport: { width: job.width, height: job.height },
    deviceScaleFactor: job.mobile ? 2 : 1.5,
    isMobile: !!job.mobile,
    hasTouch: !!job.mobile,
    httpCredentials: AUTH
      ? { username: AUTH.split(":")[0], password: AUTH.split(":").slice(1).join(":") }
      : undefined,
  });
  await ctx.addInitScript((t) => {
    try { localStorage.setItem("crush-theme", t); } catch (e) {}
  }, job.theme);
  const page = await ctx.newPage();
  await page.goto(BASE + job.url, { waitUntil: "domcontentloaded" });
  await page.waitForSelector("form.composer", { timeout: 8000 }).catch(() => {});
  await page.waitForTimeout(900);
  if (job.bottom) {
    await page.evaluate(() => {
      const sc = document.scrollingElement || document.documentElement;
      sc.scrollTop = sc.scrollHeight;
    });
    await page.waitForTimeout(300);
  }
  if (job.drawer) {
    await page.click("#nav-toggle");
    await page.waitForTimeout(400);
  }
  await page.screenshot({ path: `${OUT_DIR}/${job.name}.png` });
  console.log("ok", job.name);
  await ctx.close();
}

(async () => {
  const t = await resolveTargets();
  const chat = `/workspaces/${t.ws}/sessions/${t.msg}`;
  const fresh = `/workspaces/${t.ws}/sessions/${t.empty}`;
  const jobs = [
    { name: "d-home-white", url: "/", theme: "white-light", width: 1440, height: 900 },
    { name: "d-sessions-white", url: `/workspaces/${t.ws}/sessions`, theme: "white-light", width: 1440, height: 900 },
    { name: "d-chat-white", url: chat, theme: "white-light", width: 1440, height: 900, bottom: true },
    { name: "d-chat-solarized", url: chat, theme: "solarized-light", width: 1440, height: 900, bottom: true },
    { name: "d-chat-pantera", url: chat, theme: "pantera", width: 1440, height: 900, bottom: true },
    { name: "d-empty-solarized", url: fresh, theme: "solarized-light", width: 1440, height: 900 },
    { name: "m-chat-white", url: chat, theme: "white-light", width: 390, height: 844, mobile: true, bottom: true },
    { name: "m-drawer-white", url: chat, theme: "white-light", width: 390, height: 844, mobile: true, drawer: true },
  ];
  const browser = await chromium.launch();
  for (const j of jobs) {
    if (ONLY.length && !ONLY.includes(j.name)) continue;
    await shot(browser, j);
  }
  await browser.close();
})();
