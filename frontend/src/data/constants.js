// Konstanta tampilan. Data sungguhan diambil dari backend Go (lihat src/api.js).
export const methodLabel = { webhook: 'Webhook / REST API', worker: 'Worker audit log' }
export const severities = ['Kritis', 'Tinggi', 'Sedang', 'Rendah']
export const threatTypes = [
  'SQL Injection', 'XSS', 'Brute Force', 'Credential Stuffing', 'Path Traversal',
  'Command Injection', 'Request Flooding', 'Akses Tidak Sah', 'Lainnya',
]
export const reportPeriods = ['1 – 19 Nov 2026', '1 – 31 Okt 2026', '1 – 30 Sep 2026']
