import { CopyText, OpenFile, OpenFolder } from '../../wailsjs/go/main/App';
import { esc, formatBytes, formatTime } from './format';
import { showToast } from './toast';

export function renderHistory(historyItems, filter) {
  const listEl = document.getElementById('feed-list');
  document.querySelectorAll('.filter-pill').forEach((p) => {
    p.classList.toggle('active', p.dataset.filter === filter);
  });

  const items = (historyItems || []).filter((item) => {
    if (filter === 'all') return true;
    if (filter === 'text') return item.kind === 'text';
    return item.kind === 'media' || item.kind === 'file';
  });

  if (items.length === 0) {
    listEl.innerHTML = `
      <div class="empty-state">
        <p style="font-weight:600;color:var(--text);">No transfers yet</p>
        <p>Pair your Android phone with QR, then share photos, videos, or text here.</p>
      </div>
    `;
    return;
  }

  listEl.innerHTML = items.map((item, idx) => {
    const isText = item.kind === 'text';
    const isOut = item.direction === 'out';
    const failed = item.status === 'failed';
    const iconCls = failed ? 'failed' : isText ? 'text' : isOut ? 'out' : 'media';
    const iconSvg = isText
      ? `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>`
      : isOut
        ? `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>`
        : `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="4" width="20" height="16" rx="2"/><polygon points="10 9 15 12 10 15 10 9"/></svg>`;

    const metaParts = [];
    if (item.sizeBytes) metaParts.push(formatBytes(item.sizeBytes));
    if (item.speedMBs && item.speedMBs > 0.05) metaParts.push(`${item.speedMBs.toFixed(1)} MB/s`);
    if (item.chunks) metaParts.push(`${item.chunks} chunks`);
    if (isText) metaParts.push(item.status === 'copied' ? 'Auto-copied' : (failed ? 'Not delivered' : (isOut ? 'Sent' : 'Received')));
    else if (failed) metaParts.push('No Android connected');
    const timeStr = formatTime(item.createdAt);
    if (timeStr) metaParts.push(timeStr);

    const actionBtns = isText
      ? `<button class="btn hist-copy" data-text="${esc(item.text || item.title)}">Copy</button>`
      : `<button class="btn hist-open" data-path="${esc(item.filePath || '')}">Open</button>
         <button class="btn btn-ghost hist-folder" data-path="${esc(item.filePath || '')}">Folder</button>`;

    return `
      <div class="hist-card" style="animation-delay: ${Math.min(idx * 35, 210)}ms">
        <div class="hist-left">
          <div class="hist-icon ${iconCls}">${iconSvg}</div>
          <div class="hist-info">
            <p class="hist-title">${esc(item.title)}</p>
            <p class="hist-meta tabular">${esc(metaParts.join(' • '))}</p>
          </div>
        </div>
        <div class="hist-actions">${actionBtns}</div>
      </div>
    `;
  }).join('');

  listEl.querySelectorAll('.hist-copy').forEach((b) => {
    b.addEventListener('click', () => {
      CopyText(b.dataset.text)
        .then(() => showToast('Copied to clipboard', b.dataset.text))
        .catch((err) => showToast('Copy failed', String(err), 'warn'));
    });
  });
  listEl.querySelectorAll('.hist-open').forEach((b) => {
    b.addEventListener('click', () => {
      if (b.dataset.path) {
        OpenFile(b.dataset.path).catch((err) => showToast('Open failed', String(err), 'warn'));
      }
    });
  });
  listEl.querySelectorAll('.hist-folder').forEach((b) => {
    b.addEventListener('click', () => {
      if (b.dataset.path) {
        OpenFolder(b.dataset.path).catch((err) => showToast('Open folder failed', String(err), 'warn'));
      }
    });
  });
}
