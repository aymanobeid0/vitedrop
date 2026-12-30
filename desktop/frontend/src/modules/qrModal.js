import { GetPairingInfo, RegenerateToken } from '../../wailsjs/go/main/App';
import { maskToken } from './format';
import { showToast } from './toast';

export async function openPairingModal() {
  try {
    const info = await GetPairingInfo();
    document.getElementById('qr-img').src = info.qrImage;
    document.getElementById('qr-endpoint').textContent = `${info.payload.ip}:${info.payload.port}`;
    document.getElementById('qr-device').textContent = info.payload.deviceName;
    document.getElementById('qr-token').textContent = maskToken(info.payload.token);
    document.getElementById('modal-qr').classList.remove('hidden');
  } catch (err) {
    showToast('QR generation failed', String(err), 'warn');
  }
}

export function initQrModal() {
  const modal = document.getElementById('modal-qr');
  document.getElementById('btn-pair').addEventListener('click', openPairingModal);
  const heroPairBtn = document.getElementById('btn-hero-pair');
  if (heroPairBtn) heroPairBtn.addEventListener('click', openPairingModal);
  document.getElementById('btn-close-qr').addEventListener('click', () => modal.classList.add('hidden'));
  document.getElementById('btn-done-qr').addEventListener('click', () => modal.classList.add('hidden'));
  modal.addEventListener('click', (e) => {
    if (e.target.id === 'modal-qr') modal.classList.add('hidden');
  });
  document.getElementById('btn-regen-token').addEventListener('click', async () => {
    try {
      const info = await RegenerateToken();
      document.getElementById('qr-img').src = info.qrImage;
      document.getElementById('qr-token').textContent = maskToken(info.payload.token);
      showToast('Token regenerated', 'Scan the new QR code on Android');
    } catch (err) {
      showToast('Token reset failed', String(err), 'warn');
    }
  });
}
