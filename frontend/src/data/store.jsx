import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { api, openAlertStream, setToken, setUnauthorizedHandler } from '../api'

// State global: pengguna yang login + notifikasi alert (real-time lewat SSE, polling sebagai cadangan).
const StoreContext = createContext(null)

const loadUser = () => {
  try {
    return JSON.parse(sessionStorage.getItem('sibersentri-user'))
  } catch {
    return null
  }
}

// Peran Admin: akses penuh. Analis: memantau, menangani alert, laporan, dan model (tanpa ubah konfigurasi).
export const isAdmin = (user) => user?.role === 'Admin'

export function StoreProvider({ children }) {
  const [user, setUserState] = useState(loadUser)
  const [notifications, setNotifications] = useState([])
  const [toast, setToast] = useState(null) // notifikasi baru yang muncul sebagai toast
  const [live, setLive] = useState(false) // koneksi stream real-time aktif
  const [alertTick, setAlertTick] = useState(0) // bertambah setiap ada alert baru, untuk memuat ulang halaman
  const seen = useRef(null) // id notifikasi yang sudah pernah diterima

  const setUser = useCallback((u, token) => {
    setUserState(u)
    if (token !== undefined) setToken(token)
    if (!u) setToken('')
    try {
      if (u) sessionStorage.setItem('sibersentri-user', JSON.stringify(u))
      else sessionStorage.removeItem('sibersentri-user')
    } catch {
      // storage tidak tersedia, abaikan
    }
  }, [])

  // Sesi ditolak server (kedaluwarsa, akun dinonaktifkan): keluar otomatis
  useEffect(() => {
    setUnauthorizedHandler(() => setUser(null))
  }, [setUser])

  const logout = async () => {
    try {
      await api.logout()
    } catch {
      // tetap keluar walau server tidak terjangkau
    }
    setUser(null)
  }

  const refreshNotifications = useCallback(async () => {
    try {
      const list = await api.notifications()
      if (seen.current) {
        const fresh = list.find((n) => !seen.current.has(n.alertId))
        if (fresh) setToast(fresh)
      }
      seen.current = new Set(list.map((n) => n.alertId))
      setNotifications(list)
    } catch {
      // backend belum jalan; coba lagi berikutnya
    }
  }, [])

  useEffect(() => {
    if (!user) return
    refreshNotifications()
    // Stream real-time: alert baru langsung masuk tanpa menunggu polling
    const es = openAlertStream()
    es.addEventListener('ready', () => setLive(true))
    es.addEventListener('alert', () => {
      refreshNotifications()
      setAlertTick((t) => t + 1)
    })
    es.onerror = () => setLive(false) // EventSource mencoba sambung ulang sendiri
    // Polling cadangan bila stream terputus (misalnya diblokir proxy)
    const t = setInterval(refreshNotifications, 30000)
    return () => {
      es.close()
      setLive(false)
      clearInterval(t)
    }
  }, [user, refreshNotifications])

  const markAllRead = async () => {
    await api.readAllNotifications()
    refreshNotifications()
  }
  const markRead = async (alertId) => {
    await api.readNotification(alertId)
    refreshNotifications()
  }

  const value = { user, setUser, logout, notifications, refreshNotifications, markAllRead, markRead, toast, setToast, live, alertTick }
  return <StoreContext.Provider value={value}>{children}</StoreContext.Provider>
}

export const useStore = () => useContext(StoreContext)
