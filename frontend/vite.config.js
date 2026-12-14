import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// Port 6000 diblokir browser (ERR_UNSAFE_PORT).
// Frontend: 6002, backend Go: 6003 (diakses lewat proxy /api).
const shared = {
  port: 6002,
  strictPort: true,
  // allowedHosts: domain Cloudflare Tunnel (Vite 6 menolak host yang tidak dikenal)
  allowedHosts: ['sibersentri.puspita.dev'],
  // 127.0.0.1 (bukan localhost) agar tidak tersasar ke IPv6 ::1 di Windows
  proxy: { '/api': 'http://127.0.0.1:6003' },
}

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: shared,
  preview: shared,
})
