import * as api from '../api.js';
import { esc, bytes } from '../util.js';
import { state, markDirty, refresh, toast, toastError, openMenu, openModal, closeModal, modalShell, confirmAction, notice } from '../shell.js';

export const title = 'Proxies';
let rows, clients, exits, session, revision = 0;
const checks = new Map();

export async function load() {
  const valid = api.session.guard();
  const ticket = ++revision;
  const data = await Promise.all([api.proxies.list(), api.peers.list(), api.tunnels.list()]);
  if (!valid() || ticket !== revision) return;
  if (!session?.()) checks.clear();
  for (const id of checks.keys()) if (!data[0].some(p => p.id === id)) checks.delete(id);
  session = valid;
  [rows, clients, exits] = data;
  for (const p of rows) if (!p.applied || !p.enabled) checks.delete(p.id);
}

const traffic = n => n == null ? '—' : bytes(n);
const eligible = c => c.enabled && c.wireguard_enabled !== false;
const find = id => rows.find(p => p.id === id);

function summary(p) {
  const exit = exits.find(t => t.id === p.tunnel_id);
  const scope = p.peer_ids.map(id => clients.find(c => c.id === id));
  const status = !p.applied ? 'Pending Apply' : !p.enabled ? 'Disabled' :
    !exit?.enabled || !scope.some(c => c && eligible(c)) ? 'Blocked' : 'Enabled';
  return { exit, scope, status };
}

function row(p) {
  const { exit, scope, status } = summary(p);
  const dot = { Enabled: 'on', Disabled: 'off', Blocked: 'bad', 'Pending Apply': 'warn' }[status];
  const names = scope.map(c => !c ? 'Removed client' : c.name + (eligible(c) ? '' : ' (disabled)'));
  return `<article class="row${p.enabled ? '' : ' dim'}" aria-label="Proxy ${esc(p.name)}">
    <span class="dot ${dot}" aria-hidden="true"></span>
    <div class="row-main">
      <div class="row-title">${esc(p.name)}
        <span class="badge">${esc(p.protocol.toUpperCase())}</span>
        <span class="badge">${status}</span>
      </div>
      <div class="row-meta mono">${esc(p.host)}:${p.port} · ${esc(p.username)}</div>
      <div class="row-meta">Exit tunnel: ${esc(exit?.name || 'Missing tunnel')} · Clients: ${esc(names.join(', '))}</div>
      <div class="row-meta">Open connections: ${p.connections ?? '—'} <span class="client-traffic">· ↓ ${traffic(p.download_bytes)} · ↑ ${traffic(p.upload_bytes)}</span></div>
      <div role="status">${checks.has(p.id) ? `<span class="row-meta">${esc(checks.get(p.id))}</span>` : ''}</div>
    </div>
    <div class="row-actions">
      <button class="icon-btn more-btn" data-act="menu-proxy" data-id="${esc(p.id)}" aria-label="Actions for proxy ${esc(p.name)}" aria-haspopup="menu" aria-expanded="false">⋮</button>
    </div>
  </article>`;
}

export function view() {
  if (state.missing.has('proxies')) return notice('Proxies unavailable', 'Update the gateway to manage proxies.');
  if (!session?.()) return notice('Loading proxies', 'Reading gateway settings…');
  return `<div class="screen-head">
      <h1>Proxies</h1>
      <div class="spacer"></div>
      <button class="btn btn-primary" data-act="proxy-edit">+ Add proxy</button>
    </div>
    <div class="card">${rows.length ? rows.map(row).join('') : notice('No proxies yet', 'Add an HTTP or SOCKS5 proxy for a browser on your VPN.')}</div>
    <p class="screen-sub" style="margin-top:10px">Only selected WireGuard clients can connect. Switch the exit tunnel without changing the browser URL. Traffic totals cover open connections only.</p>`;
}

async function changed() {
  markDirty();
  await load();
  if (session?.() && state.screen === 'proxies') refresh();
}

function edit(id) {
  const p = find(id);
  const selected = new Set(p?.peer_ids);
  const field = (name, label, attrs) => `<label class="field">${label}<input name="${name}" ${attrs}></label>`;
  const body = `<form id="proxy-form" class="proxy-form">
    ${field('name','Name',`type="text" required maxlength="120" value="${esc(p?.name)}" autofocus`)}
    <label class="field">Exit tunnel<select name="tunnel_id" required><option value="">Select a tunnel</option>
      ${exits.map(t => `<option value="${esc(t.id)}" ${p?.tunnel_id === t.id ? 'selected' : ''}>${esc(t.name)}${t.enabled ? '' : ' (disabled)'}</option>`).join('')}</select></label>
    <label class="field">Protocol<select name="protocol"><option value="http">HTTP</option><option value="socks5" ${p?.protocol === 'socks5' ? 'selected' : ''}>SOCKS5 · TCP</option></select></label>
    ${field('port','Port',`type="number" min="1024" max="65535" placeholder="Automatic" value="${p?.port ?? ''}"`)}
    ${field('username','Username',`type="text" autocomplete="off" placeholder="Generate automatically" value="${esc(p?.username)}"`)}
    ${field('password','Password',`type="password" autocomplete="new-password" placeholder="${p ? 'Keep current password' : 'Generate automatically'}"`)}
    <fieldset><legend>Allowed WireGuard clients</legend>
      ${clients.filter(c => eligible(c) || selected.has(c.id)).map(c => `<label><input type="checkbox" name="peer_ids" value="${esc(c.id)}" ${selected.has(c.id) ? 'checked' : ''}> ${esc(c.name)} · ${esc(c.address)}${eligible(c) ? '' : ' (disabled)'}</label>`).join('') || 'Enable a WireGuard client first.'}
    </fieldset>
    <label><input type="checkbox" name="enabled" ${p?.enabled === false ? '' : 'checked'}> Enabled</label>
    <div class="row-meta">Save, then use Apply. If the exit fails, connections are blocked. Enabling a proxy limits sing-box logs to fatal errors to keep passwords out of logs.</div>
  </form>`;
  openModal(modalShell(p ? 'Edit proxy' : 'Add proxy', body,
    '<button class="btn" data-act="close-modal">Cancel</button><button form="proxy-form" class="btn btn-primary">Save proxy</button>'), modal => {
    const form = modal.querySelector('form');
    const save = modal.querySelector('[form="proxy-form"]');
    form.onsubmit = async event => {
      event.preventDefault();
      if (save.disabled) return;
      const valid = api.session.guard();
      const f = new FormData(form);
      const peer_ids = f.getAll('peer_ids');
      if (!peer_ids.length) return toast('Select at least one WireGuard client.', 'error');
      save.disabled = true;
      try {
        await api.proxies.save(id, { ...Object.fromEntries(f), peer_ids, port: Number(f.get('port')), enabled: f.has('enabled') });
        if (!valid()) return;
        if (form.isConnected) closeModal();
        checks.delete(id);
        await changed();
      } catch (e) {
        if (valid()) toastError(e);
      } finally { save.disabled = false; }
    };
  });
}

export const actions = {
  'menu-proxy': (id, button) => {
    const proxy = find(id);
    if (!proxy) return;
    const disabled = summary(proxy).status !== 'Enabled' || checks.get(id) === 'Checking…';
    openMenu(button, [
      { act: 'proxy-edit', id, label: 'Edit' },
      { act: 'proxy-copy', id, label: 'Copy URL' },
      { act: 'proxy-check', id, label: 'Check exit', disabled },
      { act: 'proxy-delete', id, label: 'Delete…', danger: true },
    ]);
  },
  'proxy-edit': edit,
  async 'proxy-delete'(id) {
    const valid = api.session.guard();
    if (!await confirmAction('Delete proxy', find(id).name, 'After Apply, browsers using this proxy will lose access.') || !valid()) return;
    await api.proxies.remove(id);
    if (valid()) await changed();
  },
  async 'proxy-copy'(id) {
    const valid = api.session.guard();
    const p = await api.proxies.credentials(id);
    if (!valid() || state.screen !== 'proxies') return;
    const user = encodeURIComponent(p.username), pass = encodeURIComponent(p.password);
    await navigator.clipboard.writeText(`${p.protocol}://${user}:${pass}@${p.host}:${p.port}`);
    if (valid()) toast('Proxy URL copied, including password.');
  },
  async 'proxy-check'(id) {
    const valid = api.session.guard();
    checks.set(id, 'Checking…');
    refresh();
    try {
      const result = await api.proxies.check(id);
      if (valid() && checks.has(id)) checks.set(id, result.ok ? `${result.ip} · ${result.latency_ms} ms` : 'Exit unreachable');
    } catch (e) {
      if (valid()) { checks.delete(id); toastError(e); }
    } finally { if (valid() && state.screen === 'proxies') refresh(); }
  },
};
