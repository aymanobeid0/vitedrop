import './style.css';
import {
  ClearHistory,
  CopyText,
  GetAppState,
  MinimizeToTray,
  MinimizeWindow,
  OpenFolder,
  PickAndSendFiles,
  SendFilesToPhone,
  SendTextToPhone,
  ToggleMaximize,
} from '../wailsjs/go/main/App';
import { EventsOn, OnFileDrop } from '../wailsjs/runtime/runtime';
import { WIFI_SHARE_SVG, formatBytes } from './modules/format';
import { renderHistory } from './modules/history';
import { initQrModal } from './modules/qrModal';
import { initSettingsDrawer, renderHealthAndSettings } from './modules/settingsDrawer';
import { showToast } from './modules/toast';

let state = {
  config: {
    deviceName: 'Windows 11 PC',
    inboxDir: 'D:\\ViteDrop-Inbox',
    httpPort: 45870,
    udpPort: 45871,
    autoCopyText: true,
    startWithWindows: false,
    minimizeToTray: true,
    contextMenuEnabled: false,
    theme: 'dark',
  },
  localIp: '127.0.0.1',
  peer: { connected: false },
  history: [],
  firewallOk: true,
};
let filter = 'all';
let progressHideTimer = null;

document.querySelector('#app').innerHTML = `
  <div id="shell" class="shell theme-dark">
    <div class="glass-ambient" aria-hidden="true">
      <span class="glass-orb orb-1"></span>
      <span class="glass-orb orb-2"></span>
      <span class="glass-orb orb-3"></span>
    </div>
    <header class="titlebar">
      <div class="tb-left">
        <div class="brand-mark">${WIFI_SHARE_SVG}</div>
        <span class="brand-title">ViteDrop</span>
        <div id="peer-pill" class="peer-pill">
          <span class="peer-dot"></span>
          <span id="peer-label">Waiting for Android…</span>
        </div>
      </div>

      <div class="tb-right">
        <button id="btn-pair" class="btn btn-primary" title="Pair Android via QR Code">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><path d="M14 14h3v3h-3zM18 18h3v3h-3zM18 14h3M14 18v3"/></svg>
          Pair QR
        </button>
        <button id="btn-theme" class="icon-btn theme-btn" title="Toggle Dark/Light mode" aria-label="Toggle theme">
          <svg id="icon-sun" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>
          <svg id="icon-moon" class="hidden" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
        </button>
        <button id="btn-settings" class="icon-btn" title="Settings" aria-label="Open Settings">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
        </button>
        <div class="divider-v"></div>
        <button id="btn-win-min" class="win-btn" title="Minimize" aria-label="Minimize">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 18h14"/></svg>
        </button>
        <button id="btn-win-max" class="win-btn" title="Maximize / Restore" aria-label="Maximize or restore">
          <svg width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"><rect x="2.5" y="2.5" width="11" height="11" rx="1.2"/></svg>
        </button>
        <button id="btn-win-close" class="win-btn close" title="Close to System Tray" aria-label="Close">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>
        </button>
      </div>
    </header>

    <main class="workspace">
      <section class="col-left">
        <div class="col-left-top">
          <div id="hero-card" class="hero-card">
            <div class="hero-stage" aria-hidden="true">
              <div class="hero-tile pc">
                <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
              </div>
              <div class="hero-beam">
                <div class="hero-beam-track"></div>
                <span class="hero-pulse"></span>
              </div>
              <div class="hero-tile phone">
                <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="2" width="14" height="20" rx="2.5"/><line x1="12" y1="18" x2="12.01" y2="18"/></svg>
              </div>
            </div>
            <div class="hero-footer">
              <div class="hero-text">
                <p id="hero-title" class="hero-title">Waiting for Android</p>
                <p id="hero-sub" class="hero-sub">Scan QR from ViteDrop on your phone</p>
              </div>
              <button id="btn-hero-pair" class="btn btn-primary" title="Pair Android via QR Code">Pair QR</button>
            </div>
          </div>

          <div id="dropzone" class="dropzone" role="button" tabindex="0">
            <div class="dropzone-icon">
              <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>
            </div>
            <div>
              <p class="dropzone-title">Drop files here to send</p>
              <p class="dropzone-sub">Or click to pick files from Windows 11</p>
            </div>
            <span class="chip">Chunked 4 MB • Auto-resume</span>
          </div>

          <div id="xfer-card" class="xfer-card hidden">
            <div class="xfer-row">
              <div class="xfer-name"><span class="xfer-dot"></span><span id="xfer-name">Receiving…</span></div>
              <span id="xfer-pct" class="xfer-pct tabular">0%</span>
            </div>
            <div class="progress-track"><div id="xfer-bar" class="progress-fill"></div></div>
            <div class="xfer-row tabular" style="color: var(--muted);">
              <span id="xfer-meta">0 / 0 MB • 0.0 MB/s</span>
              <span id="xfer-chunks">0/0 chunks</span>
            </div>
          </div>

          <div>
            <label for="text-input" class="field-label">Send text or link to Android</label>
            <div class="composer-box">
              <input id="text-input" class="composer-input" type="text" placeholder="Paste a link, note, or snippet…" />
              <button id="btn-send-text" class="btn btn-primary composer-send-btn" title="Send text or link" aria-label="Send text or link">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><line x1="5" y1="12" x2="19" y2="12"/><polyline points="12 5 19 12 12 19"/></svg>
              </button>
            </div>
          </div>
        </div>

        <div class="health-card">
          <div class="health-row">
            <span class="health-label">Endpoint</span>
            <span id="health-endpoint" class="health-val mono tabular" title="Click to copy">—</span>
          </div>
          <div class="health-row">
            <span class="health-label">Discovery</span>
            <span class="health-ok tabular">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
              <span id="health-udp">UDP :45871 active</span>
            </span>
          </div>
          <div class="health-row">
            <span class="health-label">Firewall</span>
            <span id="health-fw-ok" class="health-ok">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
              Firewall OK
            </span>
            <button id="btn-allow-fw" class="btn hidden" style="padding:3px 9px;color:var(--warn);border-color:rgba(245,158,11,0.4);background:var(--warn-soft);">Allow Firewall</button>
          </div>
          <div class="health-row">
            <span class="health-label">Inbox folder</span>
            <span id="health-inbox" class="health-val mono" title="Click to open folder">—</span>
          </div>
        </div>
      </section>

      <section class="col-right">
        <div class="feed-header">
          <h2 class="feed-title">Recent transfers</h2>
          <div class="filter-group">
            <button data-filter="all" class="filter-pill active">All</button>
            <button data-filter="media" class="filter-pill">Media & Files</button>
            <button data-filter="text" class="filter-pill">Text & Links</button>
            <button id="btn-clear-hist" class="btn btn-ghost">Clear</button>
          </div>
        </div>
        <div id="feed-list" class="feed-list"></div>
      </section>
    </main>

    <div id="modal-qr" class="overlay hidden">
      <div class="modal-card">
        <div class="modal-head">
          <div>
            <h3>Pair Android device</h3>
            <p>Scan once — trusted pair with no repeat prompts.</p>
          </div>
          <button id="btn-close-qr" class="icon-btn" aria-label="Close QR modal">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6 6 18M6 6l12 12"/></svg>
          </button>
        </div>
        <div class="qr-box"><img id="qr-img" alt="ViteDrop pairing QR code" /></div>
        <div class="kv-box">
          <div class="kv-row"><span style="color:var(--muted);">Local endpoint</span><span id="qr-endpoint" class="mono tabular">—</span></div>
          <div class="kv-row"><span style="color:var(--muted);">Device name</span><span id="qr-device">—</span></div>
          <div class="kv-row"><span style="color:var(--muted);">Pair token</span><span id="qr-token" class="mono tabular" style="color:var(--accent);">—</span></div>
        </div>
        <div class="modal-actions">
          <button id="btn-regen-token" class="btn">Regenerate Token</button>
          <button id="btn-done-qr" class="btn btn-primary">Done</button>
        </div>
      </div>
    </div>

    <div id="drawer-settings" class="overlay drawer-align hidden">
      <div class="drawer-card">
        <div style="display:flex;flex-direction:column;gap:18px;">
          <div class="modal-head">
            <div><h3>Settings</h3><p>Preferences save immediately.</p></div>
            <button id="btn-close-settings" class="icon-btn" aria-label="Close Settings">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6 6 18M6 6l12 12"/></svg>
            </button>
          </div>
          <div>
            <label for="set-inbox" class="field-label">Save folder</label>
            <div class="input-row">
              <input id="set-inbox" class="text-input mono" type="text" readonly />
              <button id="btn-browse-inbox" class="btn">Browse</button>
            </div>
          </div>
          <div class="settings-group">
            <div class="setting-row"><div><p class="setting-title">Auto-copy incoming text</p><p class="setting-desc">Ready for instant Ctrl+V</p></div><button id="sw-autocopy" class="switch" role="switch" aria-checked="true"></button></div>
            <div class="setting-row"><div><p class="setting-title">Start with Windows 11</p><p class="setting-desc">Launch quietly in System Tray</p></div><button id="sw-startup" class="switch" role="switch" aria-checked="false"></button></div>
            <div class="setting-row"><div><p class="setting-title">Minimize to System Tray</p><p class="setting-desc">Keep receiving when window closes</p></div><button id="sw-tray" class="switch" role="switch" aria-checked="true"></button></div>
            <div class="setting-row"><div><p class="setting-title">Right-click "Send with ViteDrop"</p><p class="setting-desc">Adds Windows Explorer menu entry</p></div><button id="sw-ctxmenu" class="switch" role="switch" aria-checked="false"></button></div>
          </div>
        </div>
        <div class="drawer-footer"><span>ViteDrop Desktop v0.1</span><span class="mono">Go + Wails</span></div>
      </div>
    </div>

    <div id="toast" class="toast hidden">
      <div id="toast-icon" class="toast-icon">
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
      </div>
      <div class="toast-body"><p id="toast-title" class="toast-title">Done</p><p id="toast-msg" class="toast-msg"></p></div>
    </div>
  </div>
`;

function renderPeer() {
  const pill = document.getElementById('peer-pill');
  const label = document.getElementById('peer-label');
  const heroCard = document.getElementById('hero-card');
  const heroTitle = document.getElementById('hero-title');
  const heroSub = document.getElementById('hero-sub');
  const heroPairBtn = document.getElementById('btn-hero-pair');
  if (state.peer && state.peer.connected) {
    const name = state.peer.name || 'Android';
    pill.classList.add('online');
    label.textContent = `${name} • Connected`;
    heroCard.classList.add('online');
    heroTitle.textContent = name;
    heroSub.textContent = 'Connected over Wi-Fi • Ready';
    if (heroPairBtn) heroPairBtn.textContent = 'Re-pair';
  } else {
    pill.classList.remove('online');
    label.textContent = 'Waiting for Android…';
    heroCard.classList.remove('online');
    heroTitle.textContent = 'Waiting for Android';
    heroSub.textContent = 'Scan QR from ViteDrop on your phone';
    if (heroPairBtn) heroPairBtn.textContent = 'Pair QR';
  }
}

function renderProgress(ev) {
  const card = document.getElementById('xfer-card');
  card.classList.remove('hidden');
  const verb = ev.direction === 'out' ? 'Sending' : 'Receiving';
  document.getElementById('xfer-name').textContent = `${verb} ${ev.fileName}`;
  document.getElementById('xfer-pct').textContent = `${ev.percent}%`;
  document.getElementById('xfer-bar').style.width = `${ev.percent}%`;
  document.getElementById('xfer-meta').textContent = `${formatBytes(ev.bytesReceived)} / ${formatBytes(ev.totalBytes)} • ${(ev.speedMBs || 0).toFixed(1)} MB/s`;
  document.getElementById('xfer-chunks').textContent = ev.totalChunks > 0 ? `${ev.chunksDone}/${ev.totalChunks} chunks` : 'Direct stream';
  clearTimeout(progressHideTimer);
  if (ev.percent >= 100) progressHideTimer = setTimeout(() => card.classList.add('hidden'), 1400);
}

// Wire window chrome & core actions
document.getElementById('btn-win-min').addEventListener('click', () => MinimizeWindow());
document.getElementById('btn-win-max').addEventListener('click', () => ToggleMaximize());
document.getElementById('btn-win-close').addEventListener('click', () => MinimizeToTray());
document.querySelector('.titlebar').addEventListener('dblclick', (e) => {
  if (!e.target.closest('.tb-right') && !e.target.closest('button')) ToggleMaximize();
});

const dropzone = document.getElementById('dropzone');
// Wire Wails v2 JS OnFileDrop so WebView2 resolves real OS file paths via postMessageWithAdditionalObjects.
OnFileDrop((_x, _y, paths) => {
  dropzone.classList.remove('wails-drop-target-active');
  if (!paths || paths.length === 0) return;
  SendFilesToPhone(paths)
    .then(() => showToast('Sent to Android', `${paths.length} file(s) offered`))
    .catch((err) => showToast('Could not send dropped file', String(err), 'warn'));
}, false);
dropzone.addEventListener('click', () => PickAndSendFiles().catch((err) => showToast('Send failed', String(err), 'warn')));
dropzone.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' || e.key === ' ') {
    e.preventDefault();
    PickAndSendFiles().catch((err) => showToast('Send failed', String(err), 'warn'));
  }
});

async function handleSendText() {
  const input = document.getElementById('text-input');
  const text = input.value.trim();
  if (!text) return;
  try {
    await SendTextToPhone(text);
    input.value = '';
    showToast('Sent to Android', text);
  } catch (err) {
    input.value = '';
    showToast('No Android connected', String(err), 'warn');
  }
}
document.getElementById('btn-send-text').addEventListener('click', handleSendText);
document.getElementById('text-input').addEventListener('keydown', (e) => { if (e.key === 'Enter') handleSendText(); });

document.getElementById('health-endpoint').addEventListener('click', () => {
  const txt = document.getElementById('health-endpoint').textContent;
  CopyText(txt).then(() => showToast('Copied endpoint', txt));
});
document.getElementById('health-inbox').addEventListener('click', () => {
  OpenFolder(state.config.inboxDir || 'D:\\ViteDrop-Inbox').catch((err) => showToast('Open folder failed', String(err), 'warn'));
});

document.querySelectorAll('.filter-pill').forEach((p) => {
  p.addEventListener('click', () => {
    filter = p.dataset.filter;
    renderHistory(state.history, filter);
  });
});

document.getElementById('btn-clear-hist').addEventListener('click', async () => {
  try {
    await ClearHistory();
    state.history = [];
    renderHistory(state.history, filter);
    showToast('History cleared', 'All transfer entries removed');
  } catch (err) {
    showToast('Clear failed', String(err), 'warn');
  }
});

initQrModal();
initSettingsDrawer(() => state);

// Live Wails backend events
EventsOn('transfer:progress', renderProgress);
EventsOn('history:added', (entry) => {
  state.history = [entry, ...(state.history || [])].slice(0, 200);
  renderHistory(state.history, filter);
});
EventsOn('peer:changed', (peer) => {
  state.peer = peer || { connected: false };
  renderPeer();
});
EventsOn('network:changed', (info) => {
  if (info && info.ip) {
    state.localIp = info.ip;
    renderHealthAndSettings(state);
    showToast('Network refreshed', `Ready on ${info.ip}:${state.config.httpPort}`);
  }
});
EventsOn('firewall:changed', (ok) => {
  state.firewallOk = !!ok;
  renderHealthAndSettings(state);
});
EventsOn('app:notice', (notice) => {
  if (notice) showToast(notice.title || 'ViteDrop', notice.message || '', notice.kind || 'ok');
});

GetAppState()
  .then((s) => {
    state = s;
    renderPeer();
    renderHealthAndSettings(state);
    renderHistory(state.history, filter);
  })
  .catch((err) => showToast('Startup error', String(err), 'warn'));
