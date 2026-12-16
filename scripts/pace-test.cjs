// node --test scripts/pace-test.cjs
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const code = fs.readFileSync(__dirname + '/../internal/webui/pace.js', 'utf8');
const { quotaPace, quotaProjection, quotaPath } = vm.runInNewContext(
  code + '\n({quotaPace,quotaProjection,quotaPath})',
);
const hour = 3600000,
  now = Date.UTC(2026, 11, 17);
const at = (ms) => new Date(ms).toISOString();
const account = { updatedAt: at(now) };
const weekly = { known: true, window: 'weekly', resetsAt: at(now + 126 * hour), remainingPercent: 78 };
const p = quotaPace(account, weekly, now);

test('42 of 168 hours, 22% used and no recent samples', () => {
  assert.equal(p.elapsed, 25);
  assert.equal(p.target, 75);
  assert.equal(p.gap, 0);
  assert.equal(quotaProjection({ ...p, used: 0 }, false, null, now).used, 0);
  const f = quotaProjection(p, false, null, now);
  assert.equal(f.at, p.end);
  assert.equal(f.used, 88);
  assert.equal(quotaProjection(p, true, null, now), null);
  assert.equal(
    quotaProjection(p, true, { minutes: 30, drop: 2, pointsPerHour: 4 }, now).at,
    now + 19.5 * hour,
  );
});
test('short period hits 100% before reset', () => {
  const q = quotaPace(
    account,
    { ...weekly, window: '5h', resetsAt: at(now + 3 * hour), remainingPercent: 50 },
    now,
  );
  assert.equal(q.elapsed, 40);
  const f = quotaProjection(q, false, null, now);
  assert.equal(f.at, now + 2 * hour);
  assert.equal(f.used, 100);
});
test('ignore stale, future and unsupported readings', () => {
  for (const changes of [{ error: 'failed' }, { updatedAt: at(now - 16 * 60000) }, { pending: true }])
    assert.equal(quotaPace({ ...account, ...changes }, weekly, now), null);
  for (const changes of [
    { window: 'monthly' },
    { resetsAt: at(now) },
    { known: false },
    { resetsAt: at(now + 169 * hour) },
    { resetsAt: null },
  ])
    assert.equal(quotaPace(account, { ...weekly, ...changes }, now), null);
});
test('history keeps matching observations and skips gaps', () => {
  const row = (m, props) => ({
    e: [{ s: 'a', w: 'weekly', r: 80, x: p.end / 1000, o: now / 1000 - m * 60, ...props }],
  });
  const path = quotaPath(
    p,
    [
      row(90),
      row(80, { s: 'b' }),
      row(70, { w: '5h' }),
      row(60, { x: 1 }),
      row(50, { o: 0 }),
      row(5),
      row(5),
    ],
    'a',
    'weekly',
    5,
  );
  assert.equal(path.match(/M/g).length, 2);
  assert.equal(path.match(/L/g).length, 1);
});

test('reject malformed recent estimates and separate refills', () => {
  const est = { pointsPerHour: 4, minutes: 30, drop: 2, runsOut: 'bad' };
  assert.equal(quotaProjection(p, true, est, now), null);
  est.runsOut = at(now + hour);
  assert.equal(quotaProjection(p, true, est, now).at, now + hour);
  const row = { e: [{ s: 'a', w: 'weekly', o: now / 1000 - 60, x: p.end / 1000, r: 60 }] };
  assert.equal(quotaPath(p, [row], 'a', 'weekly', 5).match(/M/g).length, 2);
});
