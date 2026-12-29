let toastTimer = null;

export function showToast(title, message, kind = 'ok') {
  const toast = document.getElementById('toast');
  const icon = document.getElementById('toast-icon');
  document.getElementById('toast-title').textContent = title;
  document.getElementById('toast-msg').textContent = message || '';
  icon.classList.toggle('warn', kind === 'warn');
  toast.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.add('hidden'), 3400);
}
