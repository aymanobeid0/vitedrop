import { EnableFirewall, PickInboxFolder, UpdateSettings } from '../../wailsjs/go/main/App';
import { showToast } from './toast';

export function applyTheme(theme) {
  const shell = document.getElementById('shell');
  const isDark = theme !== 'light';
  shell.classList.toggle('theme-dark', isDark);
  shell.classList.toggle('theme-light', !isDark);
  document.getElementById('icon-sun').classList.toggle('hidden', !isDark);
  document.getElementById('icon-moon').classList.toggle('hidden', isDark);
}

export function renderHealthAndSettings(state) {
  const c = state.config || {};
  document.getElementById('health-endpoint').textContent = `${state.localIp}:${c.httpPort || 45870}`;
  document.getElementById('health-udp').textContent = `UDP :${c.udpPort || 45871} active`;
  document.getElementById('health-fw-ok').classList.toggle('hidden', !state.firewallOk);
  document.getElementById('btn-allow-fw').classList.toggle('hidden', !!state.firewallOk);
  document.getElementById('health-inbox').textContent = c.inboxDir || 'D:\\ViteDrop-Inbox';
  document.getElementById('set-inbox').value = c.inboxDir || 'D:\\ViteDrop-Inbox';
  document.getElementById('sw-autocopy').setAttribute('aria-checked', String(!!c.autoCopyText));
  document.getElementById('sw-startup').setAttribute('aria-checked', String(!!c.startWithWindows));
  document.getElementById('sw-tray').setAttribute('aria-checked', String(!!c.minimizeToTray));
  document.getElementById('sw-ctxmenu').setAttribute('aria-checked', String(!!c.contextMenuEnabled));
  applyTheme(c.theme || 'dark');
}

export function initSettingsDrawer(getState) {
  const drawer = document.getElementById('drawer-settings');
  document.getElementById('btn-settings').addEventListener('click', () => drawer.classList.remove('hidden'));
  document.getElementById('btn-close-settings').addEventListener('click', () => drawer.classList.add('hidden'));
  drawer.addEventListener('click', (e) => {
    if (e.target.id === 'drawer-settings') drawer.classList.add('hidden');
  });

  document.getElementById('btn-theme').addEventListener('click', async () => {
    const state = getState();
    const next = state.config.theme === 'light' ? 'dark' : 'light';
    try {
      state.config = await UpdateSettings({ theme: next });
      applyTheme(state.config.theme);
    } catch (err) {
      showToast('Theme update failed', String(err), 'warn');
    }
  });

  document.getElementById('btn-browse-inbox').addEventListener('click', async () => {
    const state = getState();
    try {
      const dir = await PickInboxFolder();
      if (dir) {
        state.config.inboxDir = dir;
        renderHealthAndSettings(state);
        showToast('Inbox folder updated', dir);
      }
    } catch (err) {
      showToast('Folder update failed', String(err), 'warn');
    }
  });

  document.getElementById('btn-allow-fw').addEventListener('click', async () => {
    const state = getState();
    try {
      const ok = await EnableFirewall();
      state.firewallOk = !!ok;
      renderHealthAndSettings(state);
      showToast(
        ok ? 'Firewall enabled' : 'Firewall rule pending',
        ok ? 'Ports 45870/TCP and 45871/UDP allowed' : 'Approve the Windows UAC prompt to allow LAN access',
        ok ? 'ok' : 'warn'
      );
    } catch (err) {
      showToast('Firewall setup failed', String(err), 'warn');
    }
  });

  const switches = [
    ['sw-autocopy', 'autoCopyText'],
    ['sw-startup', 'startWithWindows'],
    ['sw-tray', 'minimizeToTray'],
    ['sw-ctxmenu', 'contextMenuEnabled'],
  ];
  switches.forEach(([id, key]) => {
    document.getElementById(id).addEventListener('click', async () => {
      const state = getState();
      try {
        state.config = await UpdateSettings({ [key]: !state.config[key] });
        renderHealthAndSettings(state);
      } catch (err) {
        showToast('Setting update failed', String(err), 'warn');
      }
    });
  });
}
