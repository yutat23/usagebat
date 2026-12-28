(() => {
  'use strict';
  const $ = (selector) => document.querySelector(selector);
  const mode = location.pathname.split('/').pop(),
    dashboard = mode === 'dashboard',
    widget = mode === 'widget';
  document.body.className = mode;
  let data,
    tab = 'now',
    selected = '',
    expanded = '',
    minutes = 120,
    request = 0,
    pending = false,
    draft = '';
  let currentSeries,
    seriesKeys = [],
    mergeTarget = '',
    mergeFrom = '';
  let history = [],
    imported = [],
    activity,
    group = 'project',
    replay = null,
    seriesKey = '',
    loading = false;
  const esc = (value) =>
    String(value ?? '').replace(
      /[&<>"']/g,
      (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c],
    );
  const t = (ja, en) => ((data?.lang || navigator.language.slice(0, 2)) === 'ja' ? ja : en);
  const pct = (n) => (n == null ? '?' : Number(n.toFixed(1)) + '%');
  const clock = (at) => new Date(at).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  const stamp = (at) => {
    if (!at) return '—';
    const d = new Date(at);
    return (
      (d.toDateString() === new Date().toDateString() ? '' : d.getMonth() + 1 + '/' + d.getDate() + ' ') +
      clock(at)
    );
  };
  const windowName = (w) =>
    ({ '5h': t('5時間', '5h'), weekly: t('週間', 'Week'), monthly: t('月間', 'Month') })[w] || '?';
  // This is a wall-clock deadline, independent of working days and forecasts.
  function weeklyTime(at) {
    const d = new Date(at);
    if (!at || !Number.isFinite(d.getTime())) return t('時刻不明', 'Time unknown');
    const jp = d.getMonth() + 1 + '/' + d.getDate() + '（' + '日月火水木金土'[d.getDay()] + '）';
    const en = d.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' }) + ' ';
    return t(jp, en) + clock(at);
  }
  function remainingUntil(at) {
    const minutes = Math.ceil((at - Date.now()) / 60000);
    if (minutes <= 0) return t('更新待ち', 'Awaiting update');
    const h = Math.floor(minutes / 60),
      m = minutes % 60,
      d = Math.floor(h / 24);
    if (d)
      return t(
        'あと' + d + '日' + (h % 24 ? (h % 24) + '時間' : ''),
        'in ' + d + 'd' + (h % 24 ? ' ' + (h % 24) + 'h' : ''),
      );
    if (h) return t('あと' + h + '時間' + (m ? m + '分' : ''), 'in ' + h + 'h' + (m ? ' ' + m + 'm' : ''));
    return t('あと' + m + '分', 'in ' + m + 'm');
  }
  function weeklyReset(l, compact = false) {
    if (!l) return '';
    const at = Date.parse(l.resetsAt);
    const countdown = Number.isFinite(at) ? `<span data-until="${at}">${remainingUntil(at)}</span>` : '';
    return `<span class="weekly-reset">${compact ? t('週間リセット', 'Weekly reset') : ''}
      <strong>${weeklyTime(l.resetsAt)}</strong>${countdown}</span>`;
  }
  function weeklySummary(a) {
    return weeklyReset(
      a.limits.find((l) => l.window === 'weekly'),
      true,
    );
  }
  const accounts = () => data.report.accounts;
  const account = () =>
    accounts().find((a) => a.id === selected) ||
    accounts().find((a) => a.switcher !== 'inactive') ||
    accounts()[0];
  const plan = (a) => data.plans.find((p) => p.id === a.id);
  const name = (a) => esc(a.name || a.id);
  const label = (id) => name(accounts().find((a) => a.id === id) || { id });
  function key(a) {
    const [code, color] = {
      codex: ['CX', '#2bb29c'],
      'claude-code': ['CL', '#df8354'],
      cursor: ['CU', '#9775db'],
      antigravity: ['AG', '#769ee9'],
    }[a.service] || ['—', '#86909c'];
    return `<span class="key" style="--brand:${color}">${esc(a.switcherShort || code)}</span>`;
  }
  function action(id, title, cls = '') {
    return `<button class="${cls}" data-action="${id}">${title}</button>`;
  }
  function watch(a, l, full = false) {
    const on = data.watches?.[a.id + '/' + l.window];
    if (!on && (!l.known || !(Date.parse(l.resetsAt) > Date.now()))) return '';
    const text = on
      ? t('通知を解除', 'Cancel alert')
      : full
        ? t('回復したら通知', 'Notify on recovery')
        : t('通知する', 'Notify');
    return `<button data-watch="${esc(a.id)}" data-limit="${l.window}" data-reset="${on ? 0 : Math.floor(Date.parse(l.resetsAt) / 1000)}" aria-pressed="${!!on}" class="${full ? 'block' : ''}">${on ? '✓ ' : ''}${full ? windowName(l.window) + ' · ' : ''}${text}</button>`;
  }
  function track(n) {
    return `<span class="track"><i style="width:${n ?? 0}%"></i></span>`;
  }
  function gauge(a, l) {
    const weekly = l.window === 'weekly';
    const when = weekly ? weeklyReset(l) : stamp(l.resetsAt);
    const pace = quotaPace(a, l, Date.now());
    const cls = 'gauge' + (weekly ? ' weekly' : '');
    let meter = track(l.remainingPercent);
    if (pace) {
      meter = `<button class="pace-meter" data-pace="${esc(a.id)}" data-window="${l.window}" aria-expanded="false" aria-controls="pace-panel" aria-label="${name(a)} · ${windowName(l.window)} · ${t('使用量の予想', 'Usage forecast')}">
      ${meter}<span class="stripe" style="left:${l.remainingPercent}%;width:${pace.gap}%"></span>
      <span class="tick" style="left:${pace.target}%"></span></button>`;
    }
    return `<div class="${cls}"><span>${windowName(l.window)}</span>${meter}<b>${pct(l.remainingPercent)}</b><small>${when}</small></div>`;
  }
  let recentPace = false;
  function paceChart(a, l, samples) {
    const now = Date.now(),
      p = quotaPace(a, l, now);
    if (!p) return '';
    const { start, end, duration, at, used, elapsed } = p;
    const estimate = plan(a)?.limits.find((e) => e.window === l.window);
    const future = quotaProjection(p, recentPace, estimate, now);
    const x = (time) => (800 * (time - start)) / duration;
    const elapsedTime =
      l.window === 'weekly'
        ? Number(((now - start) / 3600000).toFixed(1)) + t(' / 168時間', ' / 168h')
        : Math.floor((now - start) / 60000) + t(' / 300分', ' / 300m');
    const title = t('使用量の予想', 'Usage forecast');
    const result =
      used === 100
        ? t('上限に到達', 'Limit reached')
        : !future
          ? t('予測を保留中', 'No estimate yet')
          : future.at < end
            ? t('上限に達する予想時刻', 'Expected limit at') + ' <b>' + stamp(future.at) + '</b>'
            : t('リセット時の予想使用量', 'Expected use at reset') + ' <b>' + pct(future.used) + '</b>';
    return `<div class="bar"><b class="accent">${t('使用', 'Used')} ${pct(used)}</b><small>${t('経過', 'Elapsed')} ${pct(elapsed)} (${elapsedTime})</small></div>
      <div class="pace-plot">
      <svg viewBox="0 0 800 100" preserveAspectRatio="none" role="img" aria-label="${title}">
      <path d="M0 0H800 M0 50H800 M0 100H800" stroke="var(--edge)"/>
      <path d="M0 100L800 0" stroke="var(--dim)" opacity=".6"/>
      <path d="M${x(at)} 0V100" stroke="var(--dim)" stroke-dasharray="2 4"/>
      <path d="${quotaPath(p, samples, a.id, l.window, data.history.intervalMinutes)}" stroke="var(--fill)" stroke-width="2.5" stroke-linecap="round"/>
      ${future ? `<path class="prediction" d="M${x(at)} ${100 - used}L${x(future.at)} ${100 - future.used}" stroke="var(--prediction)" stroke-width="2.5" stroke-dasharray="6 4"/>` : ''}
      </svg>
      <span class="point" style="left:${x(at) / 8}%;bottom:${used}%"></span>
      ${future ? `<span class="point predicted" style="left:${x(future.at) / 8}%;bottom:${future.used}%"></span>` : ''}
      <small>100%</small><small>50%</small><small>0%</small></div>
      <div class="bar pace-dates"><small>${stamp(start)}</small><small>${stamp(end)}</small></div>
      <div class="bar pace-result">${result}</div>
      <div class="line pace-options">${[t('開始から', 'Since start'), t('直近', 'Recent') + (estimate?.minutes ? ' ' + estimate.minutes + t('分', 'm') : '')].map((v, i) => `<button data-rate="${i}" aria-pressed="${recentPace === !!i}">${v}</button>`).join('')}</div>`;
  }
  const panel = $('#pace-panel');
  let anchor,
    panelSamples = [];
  function closePace(restore = false) {
    panel.hidden = true;
    anchor?.setAttribute('aria-expanded', 'false');
    if (restore) anchor?.focus({ preventScroll: true });
    anchor = null;
    panelSamples = [];
  }
  function paceSource(btn) {
    const a = accounts().find((a) => a.id === btn.dataset.pace);
    const l = a?.limits.find((l) => l.window === btn.dataset.window);
    return { a, l };
  }
  function showPace(btn) {
    const { a, l } = paceSource(btn);
    const chart = l && paceChart(a, l, panelSamples);
    if (!chart) {
      closePace();
      return;
    }
    panel.innerHTML =
      `<div class="bar"><strong>${name(a)} · ${windowName(l.window)}</strong><button data-dismiss aria-label="${t('閉じる', 'Close')}">×</button></div>` +
      chart;
    panel.hidden = false;
    const rect = btn.getBoundingClientRect();
    const top = rect.top - panel.offsetHeight - 8;
    const below = rect.bottom + 8;
    const y = below + panel.offsetHeight <= innerHeight - 6 ? below : top;
    panel.style.top = Math.max(6, y) + 'px';
    panel.style.left =
      Math.max(
        6,
        Math.min(innerWidth - panel.offsetWidth - 6, rect.left + rect.width / 2 - panel.offsetWidth / 2),
      ) + 'px';
  }
  function openPace(btn) {
    if (anchor === btn) return closePace();
    closePace();
    anchor = btn;
    btn.setAttribute('aria-expanded', 'true');
    showPace(btn);
    if (anchor && data.history.enabled)
      api('history')
        .then((samples) => {
          if (anchor !== btn) return;
          panelSamples = samples || [];
          const focused = panel.contains(document.activeElement) ? document.activeElement.dataset : null;
          showPace(btn);
          if (focused)
            panel
              .querySelector(focused.rate ? '[data-rate="' + focused.rate + '"]' : '[data-dismiss]')
              ?.focus({ preventScroll: true });
        })
        .catch(() => {}); // The current reading and forecast still work offline.
  }
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || e.isComposing) return;
    if (anchor) closePace(true);
    else if (mode === 'popup' && window.chrome?.webview) window.close();
  });
  document.addEventListener('pointerdown', (e) => {
    if (anchor && !panel.contains(e.target) && !e.target.closest('[data-pace]')) closePace();
  });
  window.addEventListener('resize', () => closePace());
  window.addEventListener('scroll', () => closePace());
  function budget(a) {
    const b = plan(a).limits.find((e) => e.weekly)?.weekly;
    if (!b) return '';
    const n = a.limits.find((l) => l.window === 'weekly').remainingPercent;
    return `<div class="budget"><div class="bar"><b>${t('週間ペース', 'Weekly pace')}</b><span>${t('均等配分の目安', 'Even pace')} ${pct(b.target)}</span></div>
 <div class="track" style="position:relative">${track(n)}<i style="position:absolute;top:0;left:${Math.min(99, b.target)}%;width:2px;background:var(--ink)"></i></div>
 ${t('残り稼働日', 'Active days left')} ${b.days}${t('日', '')} · ${b.perDay} pt / ${t('日', 'day')}</div>`;
  }
  function outlook(a) {
    if (a.switcher === 'inactive') return [t('未選択', 'Inactive'), previous(a)];
    if (a.pending) return [t('取得中…', 'Reading…'), ''];
    if (a.error) return [t('更新できません', 'Update failed'), esc(a.error)];
    if (!a.updatedAt || Date.now() - Date.parse(a.updatedAt) > 900000)
      return [t('前回の取得値', 'Previous reading'), stamp(a.updatedAt)];
    const empty = a.limits.find((l) => l.known && l.remainingPercent === 0);
    if (empty?.window === 'weekly')
      return [
        t('週間枠の残量は0%', 'Weekly quota at 0%'),
        t('週間リセット', 'Weekly reset') + ' · ' + weeklyTime(empty.resetsAt),
      ];
    if (empty)
      return [t('次のリセット', 'Next reset') + ' ' + stamp(empty.resetsAt), windowName(empty.window)];
    const estimates = plan(a).limits.filter((e) => e.pointsPerHour);
    const risk = imminent(a);
    const e = risk || estimates[0];
    if (!e && a.limits.every((l) => !l.known || !l.resetsAt))
      return [
        t('予測を保留中', 'No estimate yet'),
        t('残量またはリセット時刻が不明です。', 'Missing remaining quota or reset time.'),
      ];
    if (!e)
      return [
        t('予測を保留中', 'No estimate yet'),
        data.history.enabled
          ? t(
              '同じ枠で20〜35分の記録と残量の変化が必要です。',
              'Needs 20–35 min of readings with a measurable change.',
            )
          : t('履歴の記録がオフです。', 'History is off.'),
      ];
    const rate = `${windowName(e.window)} · ${e.minutes}${t('分で', ' min · ')}${e.drop} pt`;
    const m = Math.ceil((Date.parse(e.runsOut) - Date.now()) / 60000);
    if (risk && m <= 0) return [t('再取得が必要です', 'Refresh to estimate'), rate];
    if (risk) {
      const reset = a.limits.find((l) => l.window === e.window).resetsAt;
      const gap = Math.round((Date.parse(reset) - Date.parse(e.runsOut)) / 60000);
      const duration =
        m < 60
          ? m + t('分', ' min')
          : Math.floor(m / 60) + t('時間', 'h ') + (m % 60 ? (m % 60) + t('分', 'm') : '');
      return [
        t('あと約' + duration, '~' + duration + ' left'),
        rate +
          ' · ' +
          stamp(e.runsOut) +
          t('ごろ上限', ' estimated limit') +
          (gap > 0 && gap <= 300 ? t('（約' + gap + '分待ち）', ' (~' + gap + ' min gap)') : ''),
      ];
    }
    if (e.runsOut)
      return [t('今後5時間は余裕あり', '5h of headroom'), rate + t(' のペースで予測', ' at recent pace')];
    return [
      t('リセットまで余裕あり', 'May last until reset'),
      rate + t(' のペースで予測', ' at recent pace'),
    ];
  }
  function accountTitle(a) {
    return (
      name(a) +
      (a.switcher === 'active' ? ' <small class="accent">' + t('使用中', 'In use') + '</small>' : '')
    );
  }
  function previous(a) {
    const last = data.previous?.[a.id];
    if (!last?.e?.length) return t('記録なし', 'No saved reading');
    return (
      t('前回の残量', 'Last balance') +
      ' · ' +
      stamp(1000 * last.t) +
      ' · ' +
      last.e.map((v) => windowName(v.w) + ' ' + pct(v.r)).join(' · ')
    );
  }
  function brief(a) {
    return `<button class="entry" data-id="${esc(a.id)}">${key(a)}<span class="name">${accountTitle(a)}<small>${a.switcher === 'inactive' ? previous(a) : a.pending ? t('取得中', 'Reading…') : a.error ? t('更新失敗', 'Read failed') : a.limits.map((l) => windowName(l.window) + ' ' + pct(l.remainingPercent)).join('　')}</small>${weeklySummary(a)}</span><span>›</span></button>`;
  }
  function imminent(a) {
    return plan(a)
      .limits.filter((e) => e.runsOut && Date.parse(e.runsOut) - Date.now() <= 5 * 3600000)
      .sort((x, y) => Date.parse(x.runsOut) - Date.parse(y.runsOut))[0];
  }
  function primary(a) {
    const risk = imminent(a);
    const next = risk || plan(a).limits.find((e) => e.pointsPerHour);
    return (
      a.limits.find((l) => l.remainingPercent === 0) ||
      a.limits.find((l) => l.window === next?.window) ||
      a.limits[0]
    );
  }
  function accountActions(a) {
    return `${a.bankedResets?.available ? `<small>Banked reset × ${a.bankedResets.available} · ${stamp(a.bankedResets.earliestExpiry)}</small>` : ''}
 ${a.limits.length ? watch(a, primary(a), true) : ''}`;
  }
  function comparison(a) {
    const [title, note] = outlook(a);
    const open = expanded === a.id;
    return `<section class="account comparison">
 <button class="compare-heading" data-expand="${esc(a.id)}" aria-expanded="${open}">
   ${key(a)}<strong>${accountTitle(a)}</strong><span class="end">${title}</span>
 </button>
 ${a.switcher === 'inactive' ? '<small>' + note + '</small>' : a.limits.map((l) => gauge(a, l)).join('')}
 ${
   open
     ? `<div class="more">${
         a.switcher === 'inactive'
           ? t('選択すると次回更新時に取得します。', 'Select this account in Codex Switcher to refresh it.')
           : `<small>${t('取得時刻', 'Last read')} ${stamp(a.updatedAt)}</small>
 <p class="hint">${note}</p>${accountActions(a)}`
       }</div>`
     : ''
 }
 </section>`;
  }
  function detail(a) {
    if (a.switcher === 'inactive')
      return `<section class="sheet account"><div class="line">${key(a)}<h2>${name(a)}</h2><small>${t('未選択', 'Inactive')}</small></div><p class="hint">${previous(a)}</p></section>`;
    const [title, note] = outlook(a);
    return `<section class="sheet account">
 <div class="line">${key(a)}<h2>${accountTitle(a)}</h2><small class="end">${stamp(a.updatedAt)}</small></div>
 <h1>${title}</h1><p class="hint">${note}</p>
 <div class="bar"><small>${t('現在の残量', 'Remaining')}</small><small>${t('リセット予定', 'Resets')}</small></div>
 ${a.limits.map((l) => gauge(a, l)).join('')}
 ${budget(a)}
 ${accountActions(a)}
 </section>`;
  }
  function overview() {
    if (!account())
      return `<p class="hint">${t('取得できたアカウントがありません。設定でサービスを確認してください。', 'No accounts yet. Check services in Settings.')}</p>`;
    if (widget)
      return accounts()
        .map(
          (a) =>
            `<div class="entry">${key(a)}<div style="flex:1"><b>${accountTitle(a)}</b><small>${a.switcher === 'inactive' ? previous(a) : a.limits.map((l) => windowName(l.window) + ' ' + pct(l.remainingPercent)).join(' · ') || '—'}${a.error ? ' !' : ''}</small>${a.switcher === 'inactive' ? '' : track(a.limits[0]?.remainingPercent)}${weeklySummary(a)}</div></div>`,
        )
        .join('');
    if (!dashboard && data.prefs.compareAccounts)
      return `<div class="bar"><small>${t('現在の残量', 'Remaining')}</small><small>${t('リセット予定', 'Resets')}</small></div>${accounts().map(comparison).join('')}`;
    if (!dashboard)
      return (
        detail(account()) +
        accounts()
          .filter((a) => a !== account())
          .map(brief)
          .join('')
      );
    const result = {
      fits: t('候補', 'Fits'),
      short: t('途中で上限の可能性', 'May run out'),
      unknown: t('判定保留', 'Unknown'),
    };
    return `<div class="stack"><section class="sheet">
 <div class="bar"><h2>${t('次の作業に使える枠', 'Plan a session')}</h2>
 <label>${t('作業時間', 'Duration')}<select id="duration">${[30, 60, 90, 120, 180, 240].map((n) => `<option value="${n}" ${n === minutes ? 'selected' : ''}>${n} ${t('分', 'min')}</option>`).join('')}</select></label></div>
 <p class="hint">${t('報告された全枠を直近の消費ペースで判定。未取得の値や作業中のリセットがあれば判定を保留します。', 'Based on recent rates for all reported limits. Missing evidence or a reset during work leaves the result unknown.')}</p>
 <div class="line">${accounts()
   .map(
     (a) =>
       `<span class="label tag">${key(a)} ${name(a)} <b class="${plan(a).result === 'fits' ? 'accent' : ''}">${result[plan(a).result]}</b></span>`,
   )
   .join('')}</div></section>
 <div class="grid">${accounts().map(detail).join('')}</div></div>`;
  }
  function resets() {
    const rows = accounts()
      .flatMap((a) => a.limits.map((l) => ({ a, l })))
      .sort((a, b) => (Date.parse(a.l.resetsAt) || Infinity) - (Date.parse(b.l.resetsAt) || Infinity));
    return `<section class="sheet"><p class="hint">${t('新しい枠の残量を確認したときに一度だけ通知します。', 'Notify once when a new quota is confirmed.')}</p>
 ${rows.map(({ a, l }) => `<div class="entry"><time>${l.window === 'weekly' ? weeklyReset(l) : stamp(l.resetsAt)}</time>${key(a)}<div class="name"><b>${name(a)}</b><small>${windowName(l.window)} · ${pct(l.remainingPercent)}</small></div>${watch(a, l)}</div>`).join('') || '—'}</section>`;
  }
  function jobs() {
    const available = accounts().filter((a) => a.switcher !== 'inactive');
    const running = data.jobs[0] && !data.jobs[0].end;
    const paused = running && accounts().some((a) => a.id === data.jobs[0].id && a.switcher === 'inactive');
    return `<section class="sheet"><p class="hint">${t('開始と終了時に再取得します。並行作業を含むアカウント全体の残量です。', 'Refreshes on start and stop. Changes include concurrent work on the account.')}</p>
 ${
   running
     ? `<div class="bar"><b>${esc(data.jobs[0].title)}</b>${paused ? t('終了するにはSwitcherで選択してください。', 'Select in Switcher to finish') + ' · ' + label(data.jobs[0].id) : action('stop', t('終了して保存', 'Finish'), 'primary')}${action('cancel', t('破棄', 'Discard'))}</div>`
     : !available.length
       ? '—'
       : `<form id="start" class="line"><select id="owner" aria-label="${t('アカウント', 'Account')}">${available
           .map(
             (a) => `<option value="${esc(a.id)}" ${account() === a ? 'selected' : ''}>${name(a)}</option>`,
           )
           .join(
             '',
           )}</select><input id="title" maxlength="80" style="flex:1;min-width:120px" required placeholder="${t('作業名', 'Task name')}" value="${esc(draft)}"><button class="primary">${t('開始', 'Start')}</button></form>`
 }
 ${data.jobs
   .map(
     (
       job,
     ) => `<div class="entry"><div><b>${esc(job.title)}</b> · ${label(job.id)}<small>${stamp(job.start)} – ${job.end ? stamp(job.end) : t('記録中', 'Running')}</small>
 ${job.before
   .map((l) => {
     const after = job.after?.find((x) => x.window === l.window);
     const rolled =
       after &&
       (!l.resetsAt ||
         !after.resetsAt ||
         Math.abs(Date.parse(after.resetsAt) - Date.parse(l.resetsAt)) > 300000);
     return `<small>${windowName(l.window)}　${pct(l.remainingPercent)}${after ? ' → ' + pct(after.remainingPercent) : ''} ${rolled ? t('（期間変更・不明）', '(new/unknown window)') : ''}</small>`;
   })
   .join('')}</div></div>`,
   )
   .join('')}
 ${data.jobs.length ? action('clear', t('作業記録を全て削除', 'Clear work log'), 'plain hot') : ''}</section>`;
  }

  function reports() {
    const all = new Map();
    for (const sample of [...history, ...imported]) {
      for (const v of sample.e) {
        const k = JSON.stringify([v.s, v.w]);
        if (!all.has(k)) all.set(k, { id: v.s, w: v.w, points: [] });
        all.get(k).points.push({ at: sample.t, n: v.r, x: v.x });
      }
    }
    const choices = [...all.keys()];
    if (mergeTarget && mergeFrom && all.has(mergeTarget) && all.has(mergeFrom)) {
      const local = all.get(mergeTarget),
        remote = all.get(mergeFrom);
      // Fill gaps with remote readings. Do not add percentages from two machines.
      const interval = data.history.intervalMinutes * 60;
      const merged = local.points.slice();
      let i = 0;
      for (const p of remote.points) {
        while (i < local.points.length && local.points[i].at < p.at) i++;
        if ([local.points[i - 1], local.points[i]].every((q) => !q || Math.abs(q.at - p.at) >= interval))
          merged.push(p);
      }
      all.set('combined', { id: local.id, w: local.w, points: merged.sort((a, b) => a.at - b.at) });
      choices.push('combined');
    }
    seriesKeys = choices;
    if (!all.has(seriesKey)) seriesKey = choices[0];
    const s = all.get(seriesKey);
    const remote = s?.id.startsWith('PC 2 · ');
    const targets = remote
      ? choices.filter(
          (k) =>
            k !== 'combined' &&
            !all.get(k).id.startsWith('PC 2 · ') &&
            all.get(k).w === s.w &&
            all.get(k).id.split(':')[0] === s.id.slice(7).split(':')[0],
        )
      : [];
    const merge = targets.length
      ? `<label>${t('同じアカウントを選んで空白を補完', 'Fill gaps for the same account')}<select id="merge"><option value="">—</option>${targets.map((k) => `<option value="${choices.indexOf(k)}">${label(all.get(k).id)} · ${windowName(s.w)}</option>`).join('')}</select></label>`
      : '';
    const transfer = `<section class="sheet"><h2>${t('複数PCの履歴', 'Compare computers')}</h2><p class="hint">${t('残量とアカウントIDをファイルで渡します。他のPCの値は別系列として表示し、画面を閉じると破棄します。', 'Transfer quota readings and account IDs by file. Imported data stays in this tab as separate series.')}</p>
 <div class="line">${action('export', t('履歴を書き出す', 'Export history'))}<label class="button">${t('他のPCの履歴を読み込む', 'Import history')}<input type="file" id="import" accept=".json" class="sr-file"></label>${imported.length ? action('forget', t('読み込みを解除', 'Remove import')) : ''}</div>${merge}</section>`;
    if (!s)
      return `<p class="hint">${t('表示できる履歴がありません。', 'No recorded history.')}</p>` + transfer;
    currentSeries = s;
    const pts = s.points,
      first = pts[0].at,
      last = pts[pts.length - 1].at;
    const end = Date.parse(data.now) / 1000,
      week = 604800;
    const gap = Math.max(900, data.history.intervalMinutes * 150);
    const weeks = [
        { sum: 0, count: 0 },
        { sum: 0, count: 0 },
      ],
      hours = Array(24).fill(0);
    let path = '',
      low = 100,
      zero = 0,
      previous;
    const x = (at) => (((at - first) / Math.max(1, last - first)) * 800).toFixed(2);
    for (const p of pts) {
      const skip =
        !previous || p.at - previous.at > gap || (p.x && previous.x && Math.abs(p.x - previous.x) > 300);
      path += (skip ? 'M' : 'L') + x(p.at) + ' ' + (100 - p.n).toFixed(1) + ' ';
      if (p.n <= 0 && (!previous || previous.n > 0 || skip)) zero++;
      low = Math.min(low, p.n);
      const i = Math.floor((end - p.at) / week);
      if (!skip && weeks[i]) {
        const diff = Math.max(0, previous.n - p.n);
        weeks[i].sum += diff;
        weeks[i].count++;
        if (i === 0) hours[new Date(1000 * p.at).getHours()] += diff;
      }
      previous = p;
    }
    const idx = replay == null ? pts.length - 1 : Math.min(replay, pts.length - 1),
      p = pts[idx];
    const enough = last - first >= week && pts.length >= 10;
    const review = zero
      ? t(
          '残量0%の記録があります。作業が中断した時間帯を確認してください。',
          'Reached zero. Check whether your work was interrupted.',
        )
      : !enough
        ? t(
            '見直しの参考には7日以上の記録が必要です。',
            'Collect at least seven days before reviewing your plan.',
          )
        : low >= 50
          ? t(
              '観測中は常に半分以上残っています。契約の見直し候補です。',
              'At least half remained at every reading. Consider reviewing your plan.',
            )
          : t('この期間の記録に残量0%はありません。', 'No recorded zero in this period.');
    const local = accounts().find((a) => a.id === s.id && !remote && seriesKey !== 'combined');
    const limit = local?.limits.find((l) => l.window === s.w);
    const chart = limit && paceChart(local, limit, history);
    const peak = hours.indexOf(Math.max(...hours));
    return `<div class="stack">
 <section class="sheet"><div class="bar"><h2>${t('履歴・レポート', 'Reports')}</h2>
 <select id="series" aria-label="${t('対象', 'Series')}">${choices.map((k, i) => `<option value="${i}" ${k === seriesKey ? 'selected' : ''}>${k === 'combined' ? t('統合 · ', 'Combined · ') : ''}${label(all.get(k).id)} · ${windowName(all.get(k).w)}</option>`).join('')}</select></div>
 </section>
 ${
   chart
     ? `<section class="sheet" id="forecast"><h2>${t('使用量の推移と予想', 'Usage forecast')}</h2><div id="forecast-content">${chart}</div>
 <small>${t('緑は使用量、破線は予想、斜めの細線は均等に使った場合の目安です。', 'Green shows usage, dashes show the forecast and the diagonal shows an even pace.')}</small></section>`
     : ''
 }
 <section class="sheet"><h2>${t('残量の推移', 'Remaining quota')}</h2><div class="bar"><b id="reading">${stamp(1000 * p.at)}　${pct(p.n)}</b><small>100%</small></div>
 <svg class="plot" viewBox="0 0 800 100" preserveAspectRatio="none" role="img" aria-label="${t('残量の推移', 'Remaining quota')}">
 <path d="M0 0H800 M0 50H800 M0 100H800" stroke="var(--edge)" vector-effect="non-scaling-stroke" fill="none"/>
 <path d="${path}" fill="none" stroke="var(--fill)" stroke-width="2" vector-effect="non-scaling-stroke"/>
 <path id="marker" d="M${x(p.at)} 0v100" stroke="var(--ink)" vector-effect="non-scaling-stroke"/></svg>
 <div class="bar"><small>${stamp(first * 1000)}</small><small>${stamp(last * 1000)} · 0%</small></div>
 <input id="replay" aria-label="${t('過去の記録', 'Replay')}" type="range" min="0" max="${pts.length - 1}" value="${idx}">
 <div id="alongside">${alongside(s.id, p.at)}</div></section>
 <div class="grid"><section class="sheet"><h2>${t('週間レポート', 'Weekly report')}</h2>
 ${weeks.map((w, i) => `<div class="bar"><span>${i ? t('その前の7日間', 'Previous 7 days') : t('直近7日間', 'Last 7 days')}</span><b>${w.count ? w.sum.toFixed(1) + ' pt' : '—'}</b></div>`).join('')}
 <p class="hint">${t('連続して記録できた区間の減少分の合計。', 'Sum of observed drops across continuous intervals.')} ${hours[peak] > 0 ? t('最も使った時間帯 ', 'Peak hour ') + peak + ':00' : ''}</p></section>
 <section class="sheet"><h2>${t('プラン見直しの参考', 'Plan review')}</h2>
 <div class="bar"><span>${t('観測した最低残量', 'Observed minimum')}</span><b>${pct(low)}</b></div>
 <p class="hint">${review}</p><small>${t('未記録の時間帯や料金は考慮していません。', 'Gaps and pricing are not included.')}</small></section></div>
 ${transfer}</div>`;
  }
  function alongside(id, at) {
    if (!activity)
      return `<small>${t('「活動分析」で読み込むと前後15分の活動を表示します。', 'Load Activity to see events within 15 minutes.')}</small>`;
    const hits = activity.rows.filter((r) => r.account === id && Math.abs(r.at - at) <= 900);
    return `<small>${t('前後15分の活動', 'Within 15 minutes')} · ${esc([...new Set(hits.map((r) => (r.project || '?') + ' / ' + (r.model || '?')))].slice(0, 6).join(', ')) || '—'}</small>`;
  }
  function analysis() {
    const groups = {
      project: t('プロジェクト', 'Project'),
      session: t('セッション', 'Session'),
      agent: t('エージェント', 'Agent'),
      model: t('モデル', 'Model'),
      speed: t('速度・枠', 'Speed / tier'),
      hour: t('時間帯', 'Hour'),
    };
    let markup = `<section class="sheet"><div class="bar"><h2>${t('直近7日間の活動', 'Activity · Last 7 days')}</h2>${action('scan', loading ? t('読み込み中…', 'Reading…') : t('ローカル記録を読み込む', 'Read local logs'), 'tinted')}</div>
 <p class="hint">${t('CodexとClaude Codeのセッション記録を端末内で集計します。トークン数にはキャッシュを含み、枠の消費率とは一致しません。明記のないモデルや速度は不明とします。', 'Scan local Codex and Claude Code sessions. Tokens include cache and do not determine quota usage. Unreported models and speeds are unknown.')}</p>`;
    if (!activity) return markup + '</section>';
    const rows = activity.rows.filter((r) => r.account === account()?.id);
    const grouped = new Map();
    for (const r of rows) {
      const k =
        group === 'hour'
          ? new Date(r.at * 1000).getHours() + ':00'
          : r[group] ||
            (group === 'agent' ? t('メイン・未分類', 'Main / unclassified') : t('不明', 'Unknown'));
      grouped.set(k, (grouped.get(k) || 0) + r.tokens);
    }
    const entries = [...grouped.entries()].sort((a, b) => b[1] - a[1]);
    return (
      markup +
      `<div class="line"><select id="owner" aria-label="${t('アカウント', 'Account')}">${accounts()
        .map((a) => `<option value="${esc(a.id)}" ${account() === a ? 'selected' : ''}>${name(a)}</option>`)
        .join('')}</select>
 <select id="group" aria-label="${t('集計軸', 'Group by')}">${Object.entries(groups)
   .map(([k, v]) => `<option value="${k}" ${k === group ? 'selected' : ''}>${v}</option>`)
   .join('')}</select></div>
 <p class="hint">${account()?.switcher ? t('共有ログをアカウント別に判別できないため、活動分析から除外しています。', 'Shared logs cannot be attributed to one account and are excluded from activity analysis.') : activity.partial ? t('一部のみ集計しました。', 'Partial results. ') : ''} ${rows.length.toLocaleString()} events · ${rows.reduce((sum, r) => sum + r.tokens, 0).toLocaleString()} tokens</p>
 ${entries.map(([k, v]) => `<div class="entry"><div style="flex:1"><div class="bar"><span>${esc(k)}</span><b>${v.toLocaleString()}</b></div>${track((100 * v) / entries[0][1])}</div></div>`).join('')}</section>`
    );
  }
  function preferences() {
    const p = data.prefs;
    return `<div class="grid"><section class="sheet"><h2>${t('テーマ', 'Theme')}</h2><div class="line">
 ${Object.entries({ pixel: 'Classic Pixel', minimal: 'Minimal', compact: 'Compact', lcd: 'Retro LCD' })
   .map(([k, v]) => `<button data-theme="${k}" aria-pressed="${p.theme === k}">${v}</button>`)
   .join('')}</div>
 <h2 style="margin:22px 0 8px">${t('クイック表示', 'Quick view')}</h2>
 <div class="line">
 <button data-compare="false" aria-pressed="${!p.compareAccounts}">${t('1件を詳しく表示', 'Focus on one')}</button>
 <button data-compare="true" aria-pressed="${p.compareAccounts}">${t('全件を並べて表示', 'Compare all')}</button>
 </div>
 <p class="hint">${t('全件表示では、各アカウントの残量バーとリセット日時を一覧で確認できます。', 'Compare quota bars and reset times for all accounts in one list.')}</p>
 <h2 style="margin:22px 0 8px">${t('稼働曜日', 'Working days')}</h2>
 <div class="line">${t('日月火水木金土'.split(''), ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'])
   .map(
     (v, i) =>
       `<button class="narrow" data-day="${1 << i}" aria-pressed="${!!(p.days & (1 << i))}">${v}</button>`,
   )
   .join('')}</div>
 <p class="hint">${t('選択した曜日で週間枠を均等配分した場合の目安を表示します。', 'Allocate the weekly allowance evenly across these days.')}</p></section>
 <section class="sheet"><h2>${t('追加の通知', 'Smart alerts')}</h2>
 ${[
   ['forecast', t('30分以内に上限に達する見込み', 'Projected limit within 30 min')],
   ['weekly', t('週間残量が目安を10ポイント下回った', '10 points below weekly pace')],
   ['spike', t('約15分の消費ペースが直前の3倍以上', 'Recent rate at least 3× faster')],
 ]
   .map(
     ([k, v]) =>
       `<label class="switch">${v}<input type="checkbox" data-setting="${k}" ${p[k] ? 'checked' : ''}></label>`,
   )
   .join('')}
 <small>${t('全アカウントを対象に、枠ごとに各通知を1度送ります。', 'Once per alert and quota window on all accounts.')}</small></section></div>`;
  }

  function mascot() {
    const now = new Date(),
      d = now.getDate(),
      m = now.getMonth() + 1,
      hat = $('#bat .hat');
    const seasonal = m === 10 && d >= 25 ? '🎃' : m === 12 && d >= 19 && d <= 25 ? '🎅' : '';
    hat.textContent = seasonal;
    hat.classList.toggle('night', !seasonal && (now.getHours() >= 22 || now.getHours() < 6));
  }
  for (const r of document.querySelectorAll('.face rect')) {
    const pad = r.closest('.only-dark') ? 4 : 0;
    if (+r.getAttribute('y') === 29 + pad && [32, 44].includes(+r.getAttribute('x') - pad))
      r.classList.add('eye');
  }
  function react(spin) {
    if (matchMedia('(prefers-reduced-motion:reduce)').matches || !$('#bat').animate) return;
    const move = spin
      ? 'rotate(360deg)'
      : ['translateY(-6px)', 'rotate(-22deg)', 'scale(1.18)'][Math.floor(Math.random() * 3)];
    $('#bat').animate(
      spin
        ? [{ transform: 'rotate(0)' }, { transform: move }]
        : [{ transform: 'none' }, { transform: move }, { transform: 'none' }],
      { duration: 540, easing: 'ease-in-out' },
    );
  }
  // Native panels fit their height to the page: macOS takes points, Windows
  // whole device pixels. A browser window has neither host.
  const mac = window.webkit?.messageHandlers?.height,
    fit = mac || window.chrome?.webview;
  function reportHeight() {
    if (!data) return;
    const height = $('main').getBoundingClientRect().height;
    fit.postMessage(mac ? height : Math.ceil(height * devicePixelRatio));
  }
  if (fit && mode === 'popup') new ResizeObserver(reportHeight).observe($('main'));
  $('#bat').onclick = () => react(false);
  function draw() {
    closePace();
    const views = {
      now: [t('残量', 'Quota'), overview],
      reset: [t('リセット予定', 'Resets'), resets],
      work: [t('作業記録', 'Work'), jobs],
    };
    if (dashboard)
      Object.assign(views, {
        report: [t('履歴・レポート', 'Reports'), reports],
        activity: [t('活動分析', 'Activity'), analysis],
        preferences: [t('表示と通知', 'Preferences'), preferences],
      });
    document.documentElement.lang = data.lang;
    document.body.dataset.theme = data.prefs.theme;
    $('#updated').textContent = accounts().length
      ? clock(data.report.updatedAt) + t(' 更新', ' updated')
      : '';
    $('#reload').textContent = '↻ ' + t('更新', 'Refresh');
    $('nav').style.display = widget ? 'none' : 'flex';
    $('nav').innerHTML = Object.entries(views)
      .map(([id, [text]]) => `<button data-tab="${id}" aria-pressed="${tab === id}">${text}</button>`)
      .join('');
    $('#content').innerHTML = views[tab][1]();
    $('footer').innerHTML =
      (dashboard ? '' : action('dashboard', t('ダッシュボード', 'Dashboard'), 'plain accent')) +
      (widget ? '' : action('widget', t('固定表示', 'Pin'), 'plain')) +
      action('settings', t('設定', 'Settings'), 'end plain');
    mascot();
  }
  async function api(path, body) {
    const response = await fetch(
      '/planner/' + path,
      body
        ? {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Usagebat': '1' },
            body: JSON.stringify(body),
          }
        : { cache: 'no-store' },
    );
    if (!response.ok) throw Error('request');
    return response.json();
  }
  function failure() {
    $('#error').textContent = t(
      '処理できませんでした。取得状況を確認し、必要ならトレイから開き直してください。',
      'Request failed. Check your readings or reopen from the tray.',
    );
  }
  async function load(force = false) {
    for (const el of document.querySelectorAll('[data-until]')) {
      const next = remainingUntil(Number(el.dataset.until));
      if (el.textContent !== next) el.textContent = next;
    }
    const seq = ++request;
    const next = await api('data?minutes=' + minutes);
    if (seq !== request) return;
    const old = data;
    const changed =
      old?.report.updatedAt !== next.report.updatedAt ||
      JSON.stringify(old?.previous) !== JSON.stringify(next.previous) ||
      JSON.stringify(old?.report.accounts) !== JSON.stringify(next.report.accounts);
    if (
      old &&
      changed &&
      next.report.accounts.some((a) =>
        a.limits.some((l) => {
          const before = old.report.accounts
            .find((b) => b.id === a.id)
            ?.limits.find((b) => b.window === l.window);
          return (
            before &&
            Date.parse(l.resetsAt) > Date.parse(before.resetsAt) + 300000 &&
            Date.parse(before.resetsAt) <= Date.now() &&
            l.remainingPercent > 0
          );
        }),
      )
    )
      react(true);
    data = next;
    $('#error').textContent = '';
    $('#bat').classList.toggle('busy', pending || data.busy);
    if (!force && document.activeElement?.id === 'title') return;
    // An expired reset or a stale reading must also retire its marker.
    const expired = Array.from(document.querySelectorAll('[data-pace]')).some((btn) => {
      const { a, l } = paceSource(btn);
      const pace = l && quotaPace(a, l, Date.now());
      if (!pace) return true;
      const tick = btn.querySelector('.tick');
      tick.style.left = pace.target + '%';
      btn.querySelector('.stripe').style.width = pace.gap + '%';
      return false;
    });
    if (
      force ||
      expired ||
      changed ||
      (old?.busy && !next.busy) ||
      JSON.stringify([old?.prefs, old?.watches, old?.jobs]) !==
        JSON.stringify([data.prefs, data.watches, data.jobs])
    ) {
      if (tab === 'report') {
        const samples = await api('history');
        if (seq !== request) return;
        history = samples || [];
      }
      const open = anchor?.dataset;
      draw();
      if (open) {
        const btn = Array.from(document.querySelectorAll('[data-pace]')).find(
          (b) => b.dataset.pace === open.pace && b.dataset.window === open.window,
        );
        if (btn) openPace(btn);
      }
    } else if (anchor && !panel.contains(document.activeElement)) showPace(anchor);
    else if (tab === 'report' && $('#forecast')) {
      const a = accounts().find((a) => a.id === currentSeries.id);
      const l = a?.limits.find((l) => l.window === currentSeries.w);
      const chart = l && paceChart(a, l, history);
      if (!chart) $('#forecast').remove();
      else if (!$('#forecast').contains(document.activeElement)) $('#forecast-content').innerHTML = chart;
    }
  }
  async function operate(fn) {
    if (pending) return;
    pending = true;
    ++request;
    $('#bat').classList.add('busy');
    $('#reload').disabled = true;
    try {
      await fn();
      await load(true);
    } catch {
      loading = false;
      if (data) draw();
      failure();
    } finally {
      pending = false;
      loading = false;
      $('#reload').disabled = false;
      $('#bat').classList.remove('busy');
    }
  }
  async function save(changes) {
    await operate(() => api('action', { action: 'preferences', prefs: changes }));
  }
  document.addEventListener('click', async (event) => {
    const btn = event.target.closest('button');
    if (!btn || pending || btn.id === 'bat' || btn.form) return;
    const d = btn.dataset;
    if (!data) {
      load(true).catch(failure);
      return;
    }
    if (d.pace) return openPace(btn);
    if (d.dismiss !== undefined) return closePace(true);
    if (d.rate !== undefined) {
      recentPace = d.rate === '1';
      if (anchor) showPace(anchor);
      else draw();
      document.querySelector('[data-rate="' + d.rate + '"]')?.focus({ preventScroll: true });
      return;
    }
    if (d.tab) {
      tab = d.tab;
      if (tab === 'report') await operate(() => Promise.resolve());
      else draw();
      return;
    }
    if (d.compare) {
      await save({ compareAccounts: d.compare === 'true' });
      return;
    }
    if (d.expand) {
      selected = d.expand;
      expanded = expanded === d.expand ? '' : d.expand;
      draw();
      document.querySelectorAll('[data-expand]').forEach((el) => {
        if (el.dataset.expand === d.expand) el.focus({ preventScroll: true });
      });
      return;
    }
    if (d.id) {
      selected = d.id;
      draw();
      return;
    }
    if (d.theme) {
      await save({ theme: d.theme });
      return;
    }
    if (d.day) {
      const days = data.prefs.days ^ Number(d.day);
      if (days) await save({ days });
      return;
    }
    if (d.watch) {
      await operate(() =>
        api('action', { action: 'watch', id: d.watch, window: d.limit, reset: Number(d.reset) }),
      );
      return;
    }
    const id = d.action;
    if (id === 'scan') {
      loading = true;
      draw();
      await operate(async () => {
        try {
          activity = await api('activity', {});
        } finally {
          loading = false;
        }
      });
      return;
    }
    if (id === 'export') {
      const samples = history.map((s) => ({ t: s.t, e: s.e.map(({ s, w, r, x }) => ({ s, w, r, x })) }));
      const url = URL.createObjectURL(
        new Blob([JSON.stringify({ format: 'usagebat-1', samples })], { type: 'application/json' }),
      );
      const link = document.createElement('a');
      link.href = url;
      link.download = 'usagebat-history.json';
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      return;
    }
    if (id === 'forget') {
      imported = [];
      mergeTarget = mergeFrom = '';
      seriesKey = '';
      replay = null;
      draw();
      return;
    }
    if (['cancel', 'clear'].includes(id) && !btn.dataset.confirm) {
      const old = btn.textContent;
      btn.textContent =
        id === 'clear'
          ? t('再度押すと全て削除', 'Press again to clear all')
          : t('再度押すと破棄', 'Press again to discard');
      btn.dataset.confirm = 'yes';
      setTimeout(() => {
        delete btn.dataset.confirm;
        btn.textContent = old;
      }, 4000);
      return;
    }
    if (id) await operate(() => api('action', { action: id, id: data.jobs[0]?.id }));
  });
  document.addEventListener('input', (e) => {
    if (e.target.id === 'title') draft = e.target.value;
    if (e.target.id === 'replay') {
      replay = Number(e.target.value);
      const pts = currentSeries.points,
        p = pts[replay],
        first = pts[0].at;
      $('#reading').textContent = stamp(p.at * 1000) + '　' + pct(p.n);
      $('#marker').setAttribute(
        'd',
        'M' + ((p.at - first) * 800) / Math.max(1, pts[pts.length - 1].at - first) + ' 0v100',
      );
      $('#alongside').innerHTML = alongside(currentSeries.id, p.at);
    }
  });
  document.addEventListener('change', async (e) => {
    const el = e.target;
    if (pending) return;
    if (el.dataset.setting) {
      await save({ [el.dataset.setting]: el.checked });
      return;
    }
    if (el.id === 'duration') {
      minutes = Number(el.value);
      await operate(() => Promise.resolve());
    }
    if (el.id === 'owner') {
      selected = el.value;
      if (tab === 'activity') draw();
    }
    if (el.id === 'group') {
      group = el.value;
      draw();
    }
    if (el.id === 'series') {
      seriesKey = seriesKeys[Number(el.value)];
      replay = null;
      draw();
    }
    if (el.id === 'merge' && el.value !== '') {
      mergeFrom = seriesKey;
      mergeTarget = seriesKeys[Number(el.value)];
      seriesKey = 'combined';
      replay = null;
      draw();
    }
    if (el.id === 'import' && el.files[0]) {
      try {
        const file = el.files[0];
        if (file.size > 32 * 1024 * 1024) throw Error();
        const parsed = JSON.parse(await file.text());
        if (parsed.format !== 'usagebat-1' || !Array.isArray(parsed.samples)) throw Error();
        const rows = parsed.samples
          .map((s) => {
            if (!Number.isSafeInteger(s.t) || s.t < 0 || s.t > Date.now() / 1000 + 300 || !Array.isArray(s.e))
              throw Error();
            return {
              t: s.t,
              e: s.e.map((v) => {
                if (
                  typeof v.s !== 'string' ||
                  v.s.length > 256 ||
                  !['5h', 'weekly', 'monthly'].includes(v.w) ||
                  !Number.isFinite(v.r) ||
                  v.r < 0 ||
                  v.r > 100
                )
                  throw Error();
                return { s: 'PC 2 · ' + v.s, w: v.w, r: v.r, x: Number.isSafeInteger(v.x) ? v.x : 0 };
              }),
            };
          })
          .sort((a, b) => a.t - b.t);
        imported = rows;
        mergeTarget = mergeFrom = '';
        replay = null;
        if (rows[0]?.e.length) seriesKey = JSON.stringify([rows[0].e[0].s, rows[0].e[0].w]);
        $('#error').textContent = '';
        draw();
      } catch {
        $('#error').textContent = t(
          'usagebatの履歴ファイルを選択してください。',
          'Select a usagebat history export.',
        );
      }
    }
  });
  document.addEventListener('submit', (event) => {
    event.preventDefault();
    if (event.target.id !== 'start' || !draft.trim()) return;
    const id = $('#owner').value;
    operate(async () => {
      await api('action', { action: 'start', title: draft.trim(), id });
      draft = '';
    });
  });
  load(true).catch(failure);
  setInterval(() => {
    if (!pending && (!document.hidden || widget)) load().catch(failure);
  }, 10000);
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && !pending) load(true).catch(failure);
  });
})();
