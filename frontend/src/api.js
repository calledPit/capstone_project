// Klien API ke backend Go. Lewat proxy Vite: /api -> http://localhost:6003
import { useCallback, useEffect, useRef, useState } from 'react'

// Token sesi dari login (BE-01). Disimpan di sessionStorage: hilang saat tab ditutup.
const TOKEN_KEY = 'sibersentri-token'
export const getToken = () => {
  try {
    return sessionStorage.getItem(TOKEN_KEY) || ''
  } catch {
    return ''
  }
}
export const setToken = (t) => {
  try {
    if (t) sessionStorage.setItem(TOKEN_KEY, t)
    else sessionStorage.removeItem(TOKEN_KEY)
  } catch {
    // storage tidak tersedia
  }
}

// Dipanggil saat server menolak sesi (401), agar aplikasi kembali ke halaman login.
let onUnauthorized = () => {}
export const setUnauthorizedHandler = (fn) => {
  onUnauthorized = fn
}

const authHeaders = () => {
  const t = getToken()
  return t ? { Authorization: `Bearer ${t}` } : {}
}

async function request(method, path, body) {
  const res = await fetch(`/api${path}`, {
    method,
    headers: { ...authHeaders(), ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (res.status === 401 && path !== '/auth/login') onUnauthorized()
  if (res.status === 204) return null
  let data = null
  try {
    data = await res.json()
  } catch {
    // body kosong / bukan JSON
  }
  if (!res.ok) throw new Error(data?.error || `Gagal menghubungi server (${res.status}).`)
  return data
}

const qs = (params) => {
  const p = new URLSearchParams(Object.entries(params).filter(([, v]) => v))
  const s = p.toString()
  return s ? `?${s}` : ''
}

export const api = {
  login: (email, password) => request('POST', '/auth/login', { email, password }),
  logout: () => request('POST', '/auth/logout'),
  me: () => request('GET', '/auth/me'),

  users: () => request('GET', '/users'),
  createUser: (data) => request('POST', '/users', data),
  updateUser: (id, patch) => request('PATCH', `/users/${id}`, patch),
  deleteUser: (id) => request('DELETE', `/users/${id}`),
  audit: (filter = {}) => request('GET', `/audit${qs(filter)}`),

  events: (params = {}) => request('GET', `/events${qs(params)}`),

  model: () => request('GET', '/model'),
  evaluateModel: () => request('POST', '/model/evaluate'),
  updateModelConfig: (cfg) => request('PATCH', '/model/config', cfg),
  testModel: (cfg) => request('POST', '/model/test', cfg),
  dashboard: () => request('GET', '/dashboard'),

  applications: () => request('GET', '/applications'),
  createApplication: (data) => request('POST', '/applications', data),
  application: (id) => request('GET', `/applications/${id}`),
  testApplication: (id) => request('POST', `/applications/${id}/test`),
  updateApplication: (id, patch) => request('PATCH', `/applications/${id}`, patch),
  rotateApiKey: (id) => request('POST', `/applications/${id}/rotate-key`),
  deleteApplication: (id) => request('DELETE', `/applications/${id}`),

  alerts: (filter = {}) => request('GET', `/alerts${qs(filter)}`),
  alert: (id) => request('GET', `/alerts/${id}`),
  updateAlert: (id, patch) => request('PATCH', `/alerts/${id}`, patch),

  notifications: () => request('GET', '/notifications'),
  readAllNotifications: () => request('POST', '/notifications/read-all'),
  readNotification: (alertId) => request('POST', `/notifications/${alertId}/read`),

  notificationConfig: () => request('GET', '/notification-config'),
  updateChannel: (id, patch) => request('PATCH', `/notification-config/channels/${id}`, patch),
  testChannel: (id, body) => request('POST', `/notification-config/channels/${id}/test`, body ?? {}),
  createRecipient: (data) => request('POST', '/notification-config/recipients', data),
  updateRecipient: (id, patch) => request('PATCH', `/notification-config/recipients/${id}`, patch),
  deleteRecipient: (id) => request('DELETE', `/notification-config/recipients/${id}`),
  testRecipient: (id) => request('POST', `/notification-config/recipients/${id}/test`),

  reportSummary: (params) => request('GET', `/reports/summary${qs(params)}`),
  exports: () => request('GET', '/reports/exports'),
  createExport: (data) => request('POST', '/reports/exports', data),
}

// Unduh file laporan. Memakai fetch (bukan link biasa) karena perlu header Authorization.
export async function downloadExport(file) {
  const res = await fetch(`/api/reports/exports/${encodeURIComponent(file)}`, { headers: authHeaders() })
  if (res.status === 401) onUnauthorized()
  if (!res.ok) throw new Error(`Gagal mengunduh ${file} (${res.status}).`)
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = file
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

// Stream alert real-time (FE-04). EventSource tidak bisa mengirim header, jadi token lewat query.
export const openAlertStream = () => new EventSource(`/api/stream?token=${encodeURIComponent(getToken())}`)

// Hook pengambilan data. `interval` (ms) untuk polling near real-time.
export function useApi(fn, deps = [], { interval } = {}) {
  const [data, setData] = useState(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const fnRef = useRef(fn)
  fnRef.current = fn
  const seq = useRef(0) // nomor request terakhir; respons lama yang datang terlambat diabaikan

  const reload = useCallback(async () => {
    const my = ++seq.current
    try {
      const d = await fnRef.current()
      if (my !== seq.current) return
      setData(d)
      setError('')
    } catch (e) {
      if (my !== seq.current) return
      setError(e.message)
    } finally {
      if (my === seq.current) setLoading(false)
    }
  }, [])

  useEffect(() => {
    setLoading(true)
    reload()
    if (!interval) return
    const t = setInterval(reload, interval)
    return () => clearInterval(t)
  }, deps) // eslint-disable-line react-hooks/exhaustive-deps

  return { data, error, loading, reload, setData }
}
