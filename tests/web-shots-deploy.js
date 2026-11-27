// Retakes the deploy screenshots in docs/img/web (docs/walkthrough.md, section 2).
// Start, from a copy of examples/zuzalu whose vars/per-machine/zuzalu-sg1 has
// pol-tokyo-keys and pol-lanna-keys, with CCLAN_CLAN pointing at a stand-in clan:
//   cclan web --allow-write --allow-deploy --grant tokyo:deploy,lanna --listen 127.0.0.1:8603 --token operator
// then: node tests/web-shots-deploy.js <out> <federation dir> 'http://127.0.0.1:8603/#t=operator' <tokyo url> <lanna url>
const { chromium } = require('playwright');
const fs = require('fs');
const path = require('path');
const [OUT, FED, OP, TOKYO, LANNA] = process.argv.slice(2);
const wait = (p, ms) => p.waitForTimeout(ms);
async function term(p, line) {
  const before = await p.locator('#out .entry').count();
  await p.fill('#line', line);
  await p.press('#line', 'Enter');
  await p.waitForFunction((n) => document.querySelectorAll('#out .entry').length > n, before);
  await wait(p, 900);
}
const shot = (p, name) => p.screenshot({ path: path.join(OUT, name + '.png') });
(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const b = await chromium.launch();
  const vp = { viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 };

  // The operator previews tokyo; the plan ends with the Deploy button.
  let p = await b.newPage(vp);
  await p.goto(OP);
  await p.waitForSelector('#out .entry');
  await wait(p, 800);
  await term(p, 'up tokyo');
  await shot(p, '13-deploy-offer');

  // Deploy: the log follows the job until it ends.
  await p.click('.deploybox button');
  await p.waitForSelector('.joblog.ok, .joblog.bad', { timeout: 60000 });
  await wait(p, 600);
  await shot(p, '14-deploy-log');

  // The plan changed after it was shown: the old button is refused.
  await term(p, 'up tokyo');
  fs.appendFileSync(path.join(FED, 'cities', 'tokyo.toml'), '# edited after the plan was shown\n');
  await p.locator('.deploybox button').last().click();
  await wait(p, 1200);
  await shot(p, '15-deploy-plan-changed');
  await p.close();

  // tokyo's coordinators: their own city only.
  p = await b.newPage(vp);
  await p.goto(TOKYO);
  await p.waitForSelector('#out .entry');
  await wait(p, 800);
  await term(p, 'city show lanna');
  await term(p, 'node ls');
  await shot(p, '16-coordinator-page');
  await p.close();

  // lanna's grant has no :deploy, and clan vars still has keys to ask for.
  fs.rmSync(path.join(FED, 'vars', 'per-machine', 'zuzalu-sg1', 'pol-lanna-keys'), { recursive: true, force: true });
  p = await b.newPage(vp);
  await p.goto(OP);
  await p.waitForSelector('#out .entry');
  await wait(p, 800);
  await term(p, 'up lanna');
  await shot(p, '17-deploy-blocked');
  await p.close();
  await b.close();
})().catch((e) => { console.error(e); process.exit(1); });
