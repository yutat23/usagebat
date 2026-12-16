// Optional. Run via TestPlannerBrowser with Playwright on NODE_PATH.
const { chromium } = require('playwright');
const assert = require('node:assert/strict');
const path = require('node:path');

async function check(browser) {
  const page = await browser.newPage({ viewport: { width: 404, height: 605 }, colorScheme: 'light' });
  const errors = [];
  page.setDefaultTimeout(4500);
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('response', (r) => {
    if (r.status() >= 400) errors.push(r.status() + ' ' + new URL(r.url()).pathname);
  });
  const capture = async (name) => {
    const size = await page.evaluate(() => [
      document.body.scrollWidth,
      window.innerWidth,
      document.body.scrollHeight,
    ]);
    assert(size[0] <= size[1], name + ' overflow: ' + size);
    console.log(name, size);
    if (process.env.USAGEBAT_SCREENSHOTS) {
      await page.screenshot({
        path: path.join(process.env.USAGEBAT_SCREENSHOTS, name + '.png'),
        fullPage: true,
      });
    }
  };
  const wait = () => page.waitForSelector('#reload:enabled');
  const tab = async (name) => {
    await page.click('[data-tab="' + name + '"]');
    await wait();
  };
  await page.goto(process.argv[2]);
  await page.waitForSelector('h1');
  assert.equal(new URL(page.url()).search, '');
  await page.click('[data-id=codex]');
  assert.match(await page.innerText('h1'), /45/);
  const weekly = page.locator('.weekly-reset');
  assert.equal(await weekly.count(), 3);
  assert.match(await page.locator('.weekly strong').innerText(), /\d+\/\d+（[日月火水木金土]）\d\d:\d\d/);
  assert.match(await page.locator('.weekly [data-until]').innerText(), /あと4日/);
  assert.equal(new Set(await weekly.locator('strong').allTextContents()).size, 3);
  await capture('popup');
  await page.click('[data-pace=codex][data-window=weekly]');
  await page.click('[data-dismiss]');
  assert.ok(await page.locator('#pace-panel').isHidden());
  await page.click('[data-watch]');
  await page.waitForSelector('[data-watch][aria-pressed=true]');
  await tab('reset');
  assert.equal(await weekly.count(), 3);
  await capture('weekly-resets');
  await page.click('[data-watch][aria-pressed=true]');
  await wait();
  assert.equal(await page.locator('[data-watch][aria-pressed=true]').count(), 0);
  await tab('work');
  await page.fill('#title', 'Review <img src=x>');
  await page.click('#start button');
  await page.waitForSelector('[data-action=stop]');
  await page.click('[data-action=stop]');
  await page.waitForSelector('#start');
  assert.equal(await page.locator('#content img').count(), 0);
  const url = new URL(page.url());
  await page.setViewportSize({ width: 1110, height: 780 });
  await page.goto(url.origin + '/');
  await page.click('#tab-service-codex');
  await page.waitForSelector('[value="setting:codex.switcher=false"][aria-checked=true]');
  await capture('switcher-settings');
  await page.click('#tab-icon');
  const layout = (on) => '[value="setting:planner.compareAccounts=' + on + '"]';
  assert.equal(await page.getAttribute(layout(false), 'aria-checked'), 'true');
  await page.click(layout(true));
  await page.waitForSelector(layout(true) + '[aria-checked=true]');
  await capture('layout');
  await page.setViewportSize({ width: 404, height: 605 });
  await page.goto(url.origin + '/planner/popup');
  await page.waitForSelector('[data-expand]');
  assert.equal(await page.locator('.comparison').count(), 3);
  assert.equal(await page.locator('.comparison .gauge').count(), 6);
  assert.equal(await page.locator('.comparison .weekly-reset').count(), 3);
  assert.equal(await page.locator('.comparison [data-until]').count(), 3);
  assert.equal(await page.locator('.comparison .more').count(), 0);
  assert.ok(await page.evaluate(() => document.body.scrollHeight <= innerHeight));
  await capture('compare');
  const meters = page.locator('[data-pace=codex]');
  const peek = page.locator('#pace-panel');
  assert.equal(await meters.count(), 2);
  await meters.first().hover();
  assert.ok(await peek.isHidden());
  await meters.first().click();
  assert.match(await peek.innerText(), /使用 82%/);
  assert.match(await peek.innerText(), /上限に達する予想時刻/);
  await peek.locator('[data-rate="1"]').click();
  await capture('pace-short');
  await page.keyboard.press('Escape');
  assert.ok(await peek.isHidden());
  await meters.last().click();
  await peek.locator('[data-rate="0"]').click();
  assert.match(await peek.innerText(), /84%/);
  assert.ok(
    await peek
      .locator('.pace-plot small')
      .first()
      .evaluate((el) => el.offsetHeight < 18),
  );
  await capture('pace-week');
  await meters.last().click();
  assert.ok(await peek.isHidden());
  await meters.first().click();
  await page.mouse.click(2, 2);
  assert.ok(await peek.isHidden());
  await page.click('[data-expand=codex]');
  await page.waitForSelector('.comparison .more [data-watch=codex]');
  await page.click('[data-expand=codex]');
  assert.equal(await page.locator('.comparison .more').count(), 0);
  await page.setViewportSize({ width: 320, height: 510 });
  await capture('compare-narrow');
  await page.setViewportSize({ width: 404, height: 605 });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.click('[data-expand=antigravity]');
  await capture('compare-dark');
  await page.emulateMedia({ colorScheme: 'light' });
  await page.setViewportSize({ width: 1110, height: 780 });
  await page.goto(url.origin + '/planner/dashboard');
  await page.waitForSelector('#duration');
  await page.selectOption('#duration', '30');
  await wait();
  assert.match(await page.innerText('#content'), /候補/);
  assert.equal(await page.locator('.gauge.weekly').count(), 3);
  await capture('dashboard');
  await tab('report');
  await page.fill('#replay', '1');
  await capture('report');
  assert.equal(await page.locator('.pace-plot .prediction').count(), 1);
  const file = page.waitForEvent('download');
  await page.click('[data-action=export]');
  await page.setInputFiles('#import', await (await file).path());
  await page.waitForSelector('[data-action=forget]');
  await page.selectOption('#merge', { index: 1 });
  assert.match(await page.locator('#series option:checked').innerText(), /統合/);
  await tab('activity');
  await page.click('[data-action=scan]');
  await page.waitForSelector('#group');
  await tab('preferences');
  assert.equal(await page.getAttribute('[data-compare=true]', 'aria-pressed'), 'true');
  await page.click('[data-compare=false]');
  await page.waitForSelector('[data-compare=false][aria-pressed=true]');
  await page.click('button[data-theme=lcd]');
  await page.waitForSelector('body[data-theme=lcd]');
  await page.click('[data-day="1"]');
  await wait();
  await page.check('[data-setting=spike]');
  await wait();
  await page.click('button[data-theme=pixel]');
  await page.waitForSelector('body[data-theme=pixel]');
  await page.setViewportSize({ width: 320, height: 510 });
  await page.emulateMedia({ colorScheme: 'dark' });
  for (const name of ['now', 'report', 'preferences', 'reset', 'work', 'activity']) {
    await tab(name);
    await capture('narrow-' + name);
  }
  await page.goto(url.origin + '/planner/widget');
  await page.waitForSelector('.entry');
  assert.equal(await weekly.count(), 3);
  await capture('widget');
  await page.setViewportSize({ width: 350, height: 385 });
  await capture('pinned');
  // Switching changes which account has live bars, never the owner of history.
  const switcherData = async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    json.prefs.compareAccounts = true;
    const active = json.report.accounts.find((a) => a.service === 'codex');
    active.name = 'Codex 1';
    active.switcher = 'active';
    active.switcherShort = 'C1';
    const id = 'codex:sw-000000000000000000000002';
    json.report.accounts.splice(json.report.accounts.indexOf(active) + 1, 0, {
      id,
      service: 'codex',
      name: 'Home',
      switcher: 'inactive',
      switcherShort: 'C2',
      limits: [],
    });
    json.previous = { [id]: { t: Math.floor(Date.now() / 1000) - 5000, e: [{ s: id, w: 'weekly', r: 65 }] } };
    json.plans.push({ id, limits: [], result: 'unknown' });
    await route.fulfill({ response: res, json });
  };
  await page.route('**/planner/data?*', switcherData);
  await page.setViewportSize({ width: 404, height: 605 });
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(url.origin + '/planner/popup');
  await page.waitForSelector('[data-expand=codex]');
  assert.match(await page.locator('[data-expand=codex]').innerText(), /使用中/);
  const inactive = page.locator('.comparison', { hasText: 'Home' });
  assert.match(await inactive.innerText(), /前回の残量.*65%/);
  assert.equal(await inactive.locator('.gauge').count(), 0);
  await capture('switcher');
  await tab('work');
  assert.doesNotMatch(await page.locator('#owner').innerText(), /Home/);
  await page.unroute('**/planner/data?*', switcherData);
  // Weekly reset availability is independent of both forecasts and the working-day budget.
  await page.route('**/planner/data?*', async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    json.lang = 'en';
    json.history.enabled = false;
    const [first, second, third] = json.report.accounts;
    first.limits = [{ window: 'weekly', known: true, remainingPercent: 0, resetsAt: '2030-01-02T01:30:00Z' }];
    second.limits = [{ window: 'weekly', known: true, remainingPercent: 52 }];
    third.limits = [{ window: 'monthly', known: true, remainingPercent: 80 }];
    json.plans.forEach((p) => {
      p.limits = [];
    });
    await route.fulfill({ response: res, json });
  });
  await page.goto(url.origin + '/planner/popup');
  await page.waitForSelector('.weekly-reset');
  assert.equal(await page.locator('button.entry[data-id]').count(), 2);
  assert.equal(await weekly.count(), 2);
  const expected = await page.evaluate(() =>
    new Date('2030-01-02T01:30:00Z').toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' }),
  );
  assert.ok((await weekly.first().innerText()).includes(expected));
  assert.match(await weekly.last().innerText(), /Time unknown/);
  assert.equal(await weekly.last().locator('[data-until]').count(), 0);
  assert.equal(await page.locator('[data-pace]').count(), 0);
  await capture('weekly-en');
  await page.clock.install({ time: new Date('2030-01-02T01:29:50Z') });
  await page.reload();
  await page.waitForSelector('[data-until]');
  assert.equal(await weekly.first().locator('[data-until]').innerText(), 'in 1m');
  await page.clock.fastForward(11000);
  assert.equal(await weekly.first().locator('[data-until]').innerText(), 'Awaiting update');
  assert.deepEqual(errors, []);
}

(async () => {
  const browser = await chromium.launch({ headless: true });
  try {
    await check(browser);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
