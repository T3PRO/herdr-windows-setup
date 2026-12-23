const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => [...r.querySelectorAll(s)];
function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'class') e.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(e.style, v);
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, '');
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  for (const k of kids.flat()) if (k != null && k !== false) e.append(k.nodeType ? k : document.createTextNode(k));
  return e;
}
async function api(path, method, body) {
  const r = await fetch(path, { method: method || 'GET', headers: body ? { 'Content-Type': 'application/json' } : {}, body: body ? JSON.stringify(body) : undefined });
  let data = null;
  try { data = await r.json(); } catch (e) {}
  if (!r.ok) throw new Error((data && data.error) || ('HTTP ' + r.status));
  return data;
}
function startHeartbeat() {
  let bad = 0;
  const banner = h('div', { class: 'banner' }, 'Connection lost. Close this window and open it again from the Start menu.');
  document.body.append(banner);
  const beat = async () => {
    try { await api('/api/ping', 'POST', {}); bad = 0; banner.style.display = 'none'; }
    catch (e) { if (++bad >= 3) banner.style.display = 'block'; }
  };
  beat();
  setInterval(beat, 3000);
}
function chrome(res) {
  const p = res.preview, c = res.colours, r = document.documentElement.style;
  r.setProperty('--bg', c.bg); r.setProperty('--fg', c.fg); r.setProperty('--accent', c.accent);
  r.setProperty('--panel', p.sidebar_bg); r.setProperty('--panel2', p.surface_dim);
  r.setProperty('--line', p.surface1); r.setProperty('--dim', p.overlay1); r.setProperty('--sub', p.subtext0);
  r.setProperty('--good', p.green); r.setProperty('--warn', p.yellow); r.setProperty('--bad', p.red); r.setProperty('--sel', p.selection_bg);
}
function renderPreview(box, res, font) {
  const p = res.preview, pal = res.colours.palette, st = res.state;
  const v = {
    '--p-bg': res.colours.bg, '--p-fg': p.text, '--p-accent': p.accent, '--p-side': p.sidebar_bg, '--p-act': p.active_row_bg,
    '--p-selbg': p.selection_bg, '--p-dim': p.surface_dim, '--p-s0': p.surface0, '--p-s1': p.surface1,
    '--p-o0': p.overlay0, '--p-o1': p.overlay1, '--p-sub': p.subtext0,
    '--pfont': `"${(font || st.font)}", "Cascadia Mono", Consolas, monospace`,
    '--psize': Math.round(st.size * 1.333 * 10) / 10 + 'px', '--pline': String(1.25 * st.line),
    opacity: String(Math.max(0.6, st.opacity / 100)),
  };
  const dot = (c) => h('i', { class: 'dot', style: { background: c } });
  const col = (i, t) => h('span', { style: { color: pal[i] } }, t);
  const pane1 = h('div', { class: 'hp-pane focus' },
    col(2, 'user@pc'), col(4, ' ~/api '), col(5, 'main'), '\n',
    col(2, '$ '), 'git status -sb\n',
    '## main...origin/main\n',
    col(1, ' M '), 'src/server.go\n',
    col(2, ' A '), 'docs/setup.txt\n',
    col(3, '?? '), 'notes.todo\n',
    col(2, '$ '), 'go test ./...\n',
    col(2, 'ok  '), 'api/auth   0.41s\n',
    col(1, 'FAIL'), ' api/jobs   1.02s\n',
    col(6, '$ '), h('span', { style: { background: res.colours.cursor, color: res.colours.bg } }, ' '));
  const pane2 = h('div', { class: 'hp-pane' },
    col(5, '● '), 'claude  ', h('span', { style: { color: p.overlay0 } }, 'working\n'),
    '\n',
    'Reading ', col(4, 'src/server.go'), '…\n',
    'Found it: the ', col(3, 'retry'), ' loop\n',
    h('span', { class: 'sel' }, 'Fix: stop after 3 tries'), '\n',
    '\n',
    col(2, '+ if n > 3 { break }\n'), col(1, '- for {\n'),
    '\n',
    col(6, 'Apply? '), col(3, '[y/N]'));
  const hp = h('div', { class: 'hp', style: v },
    h('div', { class: 'hp-side' },
      h('div', { class: 'hp-brand' }, '▲ HERDR'),
      h('div', { class: 'hp-sec' }, 'WORKSPACES'),
      h('div', { class: 'hp-ws act' }, dot(p.green), 'api-server', h('span', { class: 'n' }, '3')),
      h('div', { class: 'hp-ws' }, dot(p.yellow), 'web-ui', h('span', { class: 'n' }, '2')),
      h('div', { class: 'hp-ws' }, dot(p.overlay0), 'docs', h('span', { class: 'n' }, '1')),
      h('div', { class: 'hp-sec' }, 'AGENTS'),
      h('div', { class: 'hp-ag' }, dot(p.yellow), 'claude', h('span', { class: 'n' }, 'work')),
      h('div', { class: 'hp-ag' }, dot(p.red), 'codex', h('span', { class: 'n' }, 'ask')),
      h('div', { class: 'hp-ag' }, dot(p.green), 'pi', h('span', { class: 'n' }, 'done'))),
    h('div', { class: 'hp-main' },
      h('div', { class: 'hp-tabs' }, h('div', { class: 'hp-tab act' }, 'agents'), h('div', { class: 'hp-tab' }, 'logs'), h('div', { class: 'hp-tab' }, 'server')),
      h('div', { class: 'hp-panes' }, pane1, pane2),
      h('div', { class: 'hp-status' }, h('span', {}, h('b', {}, 'prefix'), ' ctrl+b'), h('span', {}, '3 workspaces'), h('span', {}, h('b', {}, '●'), ' 1 agent needs you'))));
  box.replaceChildren(hp);
}
function debounce(fn, ms) { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; }
