// Wall-clock progress is independent of the user's active weekdays. Pair the
// reading with its own timestamp so a cached measurement never slows the rate.
function quotaPace(account, limit, now) {
  const duration = { '5h': 300, weekly: 10080 }[limit.window] * 60000;
  const end = Date.parse(limit.resetsAt);
  const start = end - duration;
  const at = Date.parse(account.updatedAt);
  const left = limit.remainingPercent;
  if (
    account.error ||
    account.pending ||
    !limit.known ||
    !Number.isFinite(left) ||
    left < 0 ||
    left > 100 ||
    !(at >= start && at <= now + 60000 && at < end && now >= start && now < end && now - at <= 900000)
  )
    return null;

  return { start, end, at, duration, used: 100 - left, elapsed: (100 * (now - start)) / duration };
}

function quotaProjection(pace, recent, estimate, now) {
  const { start, end, at, used } = pace;
  if (used === 100 || (recent && !estimate?.pointsPerHour)) return null;
  const rate = recent ? estimate?.drop / (estimate?.minutes * 60000) : used / (at - start);
  if (!(rate > 0 && Number.isFinite(rate))) return null;
  const hit = recent && estimate.runsOut ? Date.parse(estimate.runsOut) : at + (100 - used) / rate;
  if (hit <= now) return null;
  return { at: Math.min(hit, end), used: hit < end ? 100 : Math.min(100, used + (end - at) * rate) };
}

// Only locally observed points from the current period belong to the chart.
// A gap or a refill is a break, not evidence of steady use.
function quotaPath(pace, samples, id, windowName, interval) {
  const { start, end, at, used, duration } = pace;
  const gap = Math.max(900000, interval * 150000);
  let path = '',
    prev,
    last;
  function append(time, value) {
    if (time < start || time <= prev || time > at || !Number.isFinite(value) || value < 0 || value > 100)
      return;
    const join = time - prev <= gap && value >= last;
    path +=
      (join ? 'L' : 'M') +
      ((800 * (time - start)) / duration).toFixed(2) +
      ' ' +
      (100 - value).toFixed(2) +
      (join ? '' : 'l0 0');
    prev = time;
    last = value;
  }
  for (const sample of samples) {
    for (const entry of sample.e) {
      if (
        entry.s === id &&
        entry.w === windowName &&
        entry.o &&
        Math.abs(entry.x * 1000 - end) <= 120000 &&
        entry.o * 1000 < at
      )
        append(entry.o * 1000, 100 - entry.r);
    }
  }
  append(at, used);
  return path;
}
