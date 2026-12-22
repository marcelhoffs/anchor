// Takes the browser store images of the extension into ./out: 1280x800
// screenshots (the popup open under a mock toolbar, over a real website,
// and the settings page) and the 440x280 promo tile. Needs a throwaway
// Anchor demo at BASE with a user emma, and a copy of extension/ with
// host_permissions for BASE (headless Chrome can't answer the permission
// prompt). Never point it at a real instance.
//
//   docker run -d --name anchor-store -p 127.0.0.1:8092:8080 \
//     -e ANCHOR_BASE_URL=http://127.0.0.1:8092 -e ANCHOR_SECRET_KEY=$(openssl rand -base64 32) ghcr.io/marcelhoffs/anchor:latest
//   echo emma-demo-password | docker exec -i anchor-store /anchor user create emma --password-stdin
//   cp -R extension /tmp/ext && sed -i 's|"optional_host_permissions"|"host_permissions": ["http://127.0.0.1/*"],\n  "optional_host_permissions"|' /tmp/ext/manifest.json
//   mkdir -p store/out && chmod 777 store/out
//   docker run --rm --network host -v /tmp/ext:/ext:ro -v "$PWD/store":/s -e NODE_PATH=/home/pptruser/node_modules \
//     ghcr.io/puppeteer/puppeteer:23.10.4 node /s/shoot.js
//   docker rm -f anchor-store
const fs = require("fs");
const puppeteer = require("puppeteer");

const BASE = "http://127.0.0.1:8092";
const OUT = "/s/out";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const W = 1280;
const H = 800;
const BAR = 76; // the mock browser toolbar
const png = (file) => "data:image/png;base64," + fs.readFileSync(file).toString("base64");

(async () => {
  const browser = await puppeteer.launch({
    headless: true,
    args: ["--no-sandbox", "--disable-extensions-except=/ext", "--load-extension=/ext", "--lang=en-US"],
  });
  await sleep(1500); // the settings tab opens on install
  const page = await browser.newPage();
  await page.bringToFront();

  // Sign in, make a token and some coloured tags.
  await page.goto(BASE + "/login");
  await page.type('input[name="username"]', "emma");
  await page.type('input[name="password"]', "emma-demo-password");
  await Promise.all([page.waitForNavigation(), page.click('form[action="/login"] button')]);
  await page.goto(BASE + "/settings/tokens");
  await page.type('input[name="name"]', "Chrome");
  await Promise.all([page.waitForNavigation(), page.click('form[action="/settings/tokens"] .btn-primary')]);
  const token = await page.$eval("#new-token-value", (e) => e.value);
  const api = (method, path, body) => page.evaluate(async (BASE, token, method, path, body) => {
    const r = await fetch(BASE + "/api/v1" + path, {
      method, headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    });
    return r.status === 204 ? null : r.json();
  }, BASE, token, method, path, body);
  const colours = { Development: "green", Go: "teal", Reading: "amber", Homelab: "rose", News: "purple", Recipes: "orange", Travel: "blue" };
  for (const [name, color] of Object.entries(colours)) {
    const tg = await api("POST", "/tags", { name });
    await api("PATCH", `/tags/${tg.id}`, { color });
  }

  // Connect the extension.
  const sw = await browser.waitForTarget((t) => t.type() === "service_worker" && t.url().startsWith("chrome-extension://"));
  const id = new URL(sw.url()).host;
  const worker = await sw.worker();
  const opts = await browser.newPage();
  await opts.setViewport({ width: W, height: H });
  await opts.goto(`chrome-extension://${id}/options.html`);
  await opts.bringToFront();
  await opts.type("#server", BASE);
  await opts.type("#token", token);
  await opts.click("#save");
  await opts.waitForFunction(() => /emma/.test(document.getElementById("message").textContent));
  // As a real server would read.
  await opts.evaluate(() => {
    document.getElementById("server").value = "https://anchor.example.com/";
    document.getElementById("message").textContent = "Connected to anchor.example.com as emma.";
    document.getElementById("shortcut").textContent = "Keyboard shortcut: Alt+Shift+A opens the popup.";
  });
  await opts.mouse.move(0, 0);
  await sleep(300);
  await opts.screenshot({ path: OUT + "/3-settings.png" });

  // The popup over a page, rendered at 2x so it stays sharp.
  const site = "https://go.dev/doc/";
  await page.setViewport({ width: W, height: H - BAR });
  await page.goto(site, { waitUntil: "networkidle2" });
  // Accept the site's cookie notice, so it isn't in the picture.
  await page.evaluate(() => [...document.querySelectorAll("button")].find((b) => /^(okay|ok|accept)/i.test(b.textContent.trim()))?.click());
  await sleep(500);
  await page.bringToFront();
  await page.screenshot({ path: OUT + "/site.png" });
  const popup = async () => {
    await worker.evaluate(() => chrome.action.openPopup());
    const t = await browser.waitForTarget((t) => t.url().endsWith("/popup.html"), { timeout: 5000 });
    const p = await t.asPage();
    await p.waitForFunction(() => !document.getElementById("form").hidden && !document.body.hasAttribute("aria-busy"));
    return p;
  };
  const shootPopup = async (p, file) => {
    const height = await p.evaluate(() => Math.ceil(document.documentElement.getBoundingClientRect().height));
    await p.setViewport({ width: 388, height, deviceScaleFactor: 2 });
    await p.screenshot({ path: file });
  };

  let pop = await popup();
  await pop.$eval("#title", (e) => (e.value = "Documentation - The Go Programming Language"));
  for (const t of ["Development", "Go"]) {
    await pop.type("#tag-input", t);
    await pop.keyboard.press("Enter");
  }
  await pop.type("#notes", "Docs, the tour and the playground.");
  await pop.$eval("#notes", (e) => e.blur());
  await shootPopup(pop, OUT + "/popup-new.png");
  await pop.click("#save");
  await sleep(1200);

  pop = await popup();
  await pop.click("#favourite");
  await pop.waitForFunction(() => /favourites/.test(document.getElementById("state").textContent));
  await pop.reload(); // as it opens on a saved page, without "Added to favourites"
  await pop.waitForFunction(() => !document.getElementById("form").hidden && !document.body.hasAttribute("aria-busy"));
  await pop.mouse.move(0, 0);
  await pop.evaluate(() => document.activeElement.blur());
  await shootPopup(pop, OUT + "/popup-saved.png");

  // Compose: a mock toolbar with the address and the Anchor button, the
  // site under it, and the popup hanging from the button.
  const compose = async (popupFile, saved, file) => {
    const c = await browser.newPage();
    await c.setViewport({ width: W, height: H });
    await c.setContent(`<!DOCTYPE html><html><body style="margin:0;font:14px system-ui,sans-serif;background:#fff">
      <div style="height:${BAR}px;box-sizing:border-box;background:#dfe3e8;border-bottom:1px solid #c7ccd2">
        <div style="height:34px;display:flex;align-items:flex-end;padding-left:10px">
          <div style="height:28px;width:230px;background:#fff;border-radius:8px 8px 0 0;display:flex;align-items:center;gap:8px;padding:0 12px;font-size:12px;color:#333">
            <span style="width:14px;height:14px;border-radius:3px;background:#00add8"></span>Documentation - The Go Prog…</div>
        </div>
        <div style="height:42px;background:#fff;display:flex;align-items:center;gap:10px;padding:0 12px">
          <span style="color:#666;font-size:18px">&#8592; &#8594; &#8635;</span>
          <div style="flex:1;height:30px;border-radius:15px;background:#eef1f4;display:flex;align-items:center;padding:0 16px;color:#222">go.dev/doc/</div>
          <div style="position:relative;width:32px;height:32px;display:grid;place-items:center;border-radius:6px;background:#e6edf3">
            <img src="${png("/ext/icons/icon-32.png")}" width="20" height="20">
            ${saved ? '<span style="position:absolute;right:-2px;bottom:-2px;min-width:16px;height:16px;padding:0 3px;box-sizing:border-box;border-radius:8px;background:#16a34a;color:#fff;font:bold 11px/16px system-ui;text-align:center">&#10003;</span>' : ""}
          </div>
          <span style="color:#666;font-size:20px;padding:0 6px">&#8942;</span>
        </div>
      </div>
      <img src="${png(OUT + "/site.png")}" style="display:block;width:${W}px;height:${H - BAR}px;filter:saturate(0.9)">
      <img src="${png(popupFile)}" style="position:absolute;top:${BAR - 4}px;right:34px;width:388px;border-radius:10px;box-shadow:0 12px 40px rgb(0 0 0 / 0.3), 0 0 0 1px rgb(0 0 0 / 0.08)">
    </body></html>`);
    await c.screenshot({ path: file });
    await c.close();
  };
  await compose(OUT + "/popup-new.png", false, OUT + "/1-save.png");
  await compose(OUT + "/popup-saved.png", true, OUT + "/2-saved.png");

  // The small promo tile.
  const tile = await browser.newPage();
  await tile.setViewport({ width: 440, height: 280 });
  await tile.setContent(`<!DOCTYPE html><html><body style="margin:0;width:440px;height:280px;display:flex;flex-direction:column;justify-content:center;gap:14px;padding:0 36px;box-sizing:border-box;
      background:linear-gradient(135deg,#0369a1,#075985);color:#fff;font-family:system-ui,sans-serif">
    <div style="display:flex;align-items:center;gap:14px"><img src="${png("/ext/icons/icon-128.png")}" width="64" height="64" style="border-radius:14px;box-shadow:0 0 0 2px rgb(255 255 255 / 0.35)">
      <span style="font-size:27px;font-weight:700;letter-spacing:-0.01em;white-space:nowrap">Anchor Bookmarks</span></div>
    <div style="font-size:18px;line-height:1.35;opacity:0.92">Save pages to your own Anchor server, with tags, notes and spaces.</div>
  </body></html>`);
  await tile.screenshot({ path: OUT + "/promo-440x280.png" });

  for (const f of ["site.png", "popup-new.png", "popup-saved.png"]) fs.unlinkSync(OUT + "/" + f);
  await browser.close();
  console.log("done");
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
