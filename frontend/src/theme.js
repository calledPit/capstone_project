// Tema terang / gelap. Pilihan pengguna disimpan di localStorage; jika belum pernah
// memilih, mengikuti pengaturan sistem. Atribut awal dipasang oleh skrip di index.html
// agar tidak ada kedipan sebelum React berjalan.
import { useCallback, useEffect, useState } from 'react'

const KEY = 'sibersentri-theme'

export function currentTheme() {
  return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'
}

export function useTheme() {
  const [theme, setThemeState] = useState(currentTheme)

  // Ikuti perubahan tema sistem selama pengguna belum memilih sendiri
  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => {
      let saved = null
      try { saved = localStorage.getItem(KEY) } catch { /* abaikan */ }
      if (saved) return
      const t = mq.matches ? 'dark' : 'light'
      document.documentElement.dataset.theme = t
      setThemeState(t)
    }
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])

  const setTheme = useCallback((t) => {
    document.documentElement.dataset.theme = t
    try { localStorage.setItem(KEY, t) } catch { /* mode privat: tetap berlaku di sesi ini */ }
    setThemeState(t)
  }, [])

  return [theme, setTheme]
}
