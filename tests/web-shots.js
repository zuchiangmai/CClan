// Retakes the cclan web screenshots in docs/img/web (see docs/walkthrough.md, section 2).
// Start two pages from a fresh copy of examples/zuzalu (as a git repo), then:
//   cclan web --listen 127.0.0.1:8601 --token readonly
//   cclan web --allow-write --listen 127.0.0.1:8602 --token writable
//   node tests/web-shots.js <out> 'http://127.0.0.1:8601/#t=readonly' 'http://127.0.0.1:8602/#t=writable' [static url]
// The pages run cclan in the browser only after `go generate ./internal/cli`.
// The static url serves index.html, seed.json and app/ (see docs/cli.md).
const { chromium } = require('playwright');
const OUT = process.argv[2], URLRO = process.argv[3], URLRW = process.argv[4];
const wait = (p, ms) => p.waitForTimeout(ms);
// term types a line into the terminal and waits until it has run.
async function idle(p) {
  await p.waitForFunction(() => !document.querySelector('#live').classList.contains('busy') || document.querySelector('#ps1 .x'), null, { timeout: 60000 });
}
async function term(p, line) {
  const before = await p.locator('#lines .blk').count();
  await p.focus('#kbd');
  await p.keyboard.type(line, { delay: 2 });
  await p.keyboard.press('Enter');
  await p.waitForFunction((n) => document.querySelectorAll('#lines .blk').length > n, before);
  await idle(p);
  await wait(p, 500);
}
async function booted(p) {
  await p.waitForFunction(() => document.querySelectorAll('#lines .blk').length >= 3, null, { timeout: 60000 });
  await idle(p);
  await wait(p, 600);
}
async function design(p, top) { await p.evaluate((t) => { document.getElementById('design').scrollTop = t; }, top); await wait(p, 200); }
async function fill(p) {
  await p.fill('#display', 'Zuzalu Seoul');
  await p.fill('#about', 'Builders and researchers in Seoul, monthly gatherings.');
  await p.selectOption('#lang', 'ko');
  await p.fill('#tz', 'Asia/Seoul');
  await p.fill('#location', 'Seoul, KR');
  await p.locator('#plans label', { hasText: 'gathering' }).first().click();
  await wait(p, 200);
  // services: keep only ai and stt
  for (const id of ['link', 'geo', 'sola', 'social', 'art']) {
    const chip = p.locator(`#services label:has(input[value="${id}"])`);
    if (await chip.count() && await chip.locator('input').isChecked()) await chip.click();
  }
  for (const id of ['ai', 'stt']) {
    const chip = p.locator(`#services label:has(input[value="${id}"])`);
    if (await chip.count() && !(await chip.locator('input').isChecked())) await chip.click();
  }
  await p.check('#handles');
  await p.fill('#coord', 'did:zu:ewvi7nxzyoun6zhxrhs64oiz');
  await p.fill('#contact', '@zuseoul');
  await p.fill('#note', 'about 40 people');
  await wait(p, 400);
}
(async () => {
  const b = await chromium.launch();
  const vp = { viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 };
  // Read-only server.
  let p = await b.newPage(vp);
  await p.goto(URLRO);
  await booted(p);
  await p.screenshot({ path: OUT + '/01-start.png' });
  await term(p, 'node ls');
  await p.screenshot({ path: OUT + '/02-terminal.png' });
  await fill(p);
  await design(p, 0);
  await p.screenshot({ path: OUT + '/03-design-community.png' });
  await design(p, 100000);
  await p.screenshot({ path: OUT + '/04-design-residents-hosting.png' });
  await p.click('#preview'); await wait(p, 1200);
  await p.screenshot({ path: OUT + '/05-preview.png' });
  await term(p, 'city new x --write');
  await term(p, 'up seoul --write');
  await term(p, '-C / city ls');
  await p.screenshot({ path: OUT + '/06-read-only-gates.png' });
  await p.close();
  // Writable server.
  p = await b.newPage(vp);
  await p.goto(URLRW);
  await booted(p);
  await fill(p);
  await design(p, 100000);
  await p.click('#create'); await wait(p, 2500);
  await p.evaluate(() => { const e = [...document.querySelectorAll('#lines .blk')].find(x => (x.querySelector('.cmdtext') || {}).textContent?.startsWith('cclan city new')); if (e) e.scrollIntoView({ block: 'start' }); });
  await wait(p, 300);
  await p.screenshot({ path: OUT + '/07-create.png' });
  await term(p, 'city show seoul');
  await p.screenshot({ path: OUT + '/08-city-show.png' });
  await term(p, 'plan seoul');
  await term(p, 'up seoul');
  await p.screenshot({ path: OUT + '/09-plan-up.png' });
  await term(p, 'node show sg1');
  await p.screenshot({ path: OUT + '/10-node-show.png' });
  // The shell: Tab opens the menu of what fits, ctrl-r searches history.
  await p.focus('#kbd'); await p.keyboard.press('Control+l');
  await term(p, 'cat cities/seoul.toml | grep -n coordinators');
  await term(p, 'git log --oneline');
  await p.keyboard.type('cclan city new --n');
  await p.keyboard.press('Tab'); await wait(p, 400);
  await p.screenshot({ path: OUT + '/18-completion.png' });
  await p.keyboard.press('Escape'); await p.keyboard.press('Control+u');
  await p.keyboard.press('Control+r'); await p.keyboard.type('grep'); await wait(p, 300);
  await p.screenshot({ path: OUT + '/19-history-search.png' });
  await p.keyboard.press('Control+g');
  await p.close();
  // The same page as static files, without a server: cclan and the
  // federation live only in this browser (optional fifth argument).
  if (process.argv[5]) {
    p = await b.newPage(vp);
    await p.goto(process.argv[5]);
    await booted(p);
    await term(p, 'city new paris --name "Zuzalu Paris" --write');
    await term(p, 'up paris --write');
    await p.screenshot({ path: OUT + '/20-browser-only.png' });
    // clan and nix in the browser: answered from cclan/clan.json and the
    // flake; what needs Nix says where it runs.
    await p.keyboard.press('Control+l');
    await term(p, 'clan vars check zuzalu-sg1');
    await term(p, 'clan machines update zuzalu-sg1');
    await p.screenshot({ path: OUT + '/21-clan-in-browser.png' });
    await p.keyboard.press('Control+l');
    await term(p, 'clan machines list --tags cclan-node');
    await term(p, 'nix flake metadata');
    await p.screenshot({ path: OUT + '/22-nix-in-browser.png' });
    await p.close();
  }
  // Phone.
  const m = await b.newPage({ ...require('playwright').devices['iPhone 13'] });
  await m.goto(URLRW);
  await booted(m);
  console.log('phone scrollWidth', await m.evaluate(() => document.documentElement.scrollWidth));
  await m.evaluate(() => window.scrollTo(0, 0)); await wait(m, 300);
  await m.screenshot({ path: OUT + '/11-phone-form.png' });
  await m.locator('#term').scrollIntoViewIfNeeded(); await wait(m, 300);
  await m.screenshot({ path: OUT + '/12-phone-terminal.png' });
  await b.close();
})().catch((e) => { console.error(e); process.exit(1); });
