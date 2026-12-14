import { useEffect, useRef, useState } from 'react'
import { Link, NavLink, Navigate, Outlet, useNavigate } from 'react-router-dom'
import { Logo, BellIcon, GridIcon, AlertIcon, AppsIcon, ReportIcon, SettingsIcon, LogoutIcon, SunIcon, MoonIcon, ChipIcon, UsersIcon } from './Icons'
import { SeverityBadge } from './ui'
import { isAdmin, useStore } from '../data/store'
import { useTheme } from '../theme'
import { api, useApi } from '../api'

// Menu utama (bagian atas sidebar) untuk semua peran.
const menu = [
  { to: '/dashboard', label: 'Dashboard', Icon: GridIcon },
  { to: '/alerts', label: 'Daftar Alert', Icon: AlertIcon, badge: true },
  { to: '/applications', label: 'Aplikasi Terintegrasi', Icon: AppsIcon },
  { to: '/reports', label: 'Laporan', Icon: ReportIcon },
  { to: '/model', label: 'Model AI', Icon: ChipIcon },
]
// Menu pengaturan (bagian bawah sidebar), khusus Admin.
const adminMenu = [
  { to: '/accounts', label: 'Akun dan Audit Trail', Icon: UsersIcon },
  { to: '/notification-settings', label: 'Konfigurasi Notifikasi', Icon: SettingsIcon },
]

const initials = (name) => name.split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()

const tipCls =
  'pointer-events-none absolute left-full z-40 ml-3 whitespace-nowrap rounded-lg bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-page opacity-0 shadow-lg transition group-hover:opacity-100 group-focus-visible:opacity-100'

// Ikon sidebar dengan label melayang (tooltip) saat hover / fokus keyboard
function SideLink({ to, label, Icon, count }) {
  return (
    <NavLink
      to={to}
      aria-label={label}
      className={({ isActive }) =>
        `group relative flex h-11 w-11 items-center justify-center rounded-2xl transition ${
          isActive ? 'text-brand-400' : 'text-slate-400 hover:text-slate-700'
        }`
      }
    >
      {({ isActive }) => (
        <>
          {/* Aktif: tanpa latar dan tanpa bayangan, cukup ikon ungu yang sedikit lebih tebal */}
          <Icon className={`h-[22px] w-[22px] ${isActive ? 'stroke-[2.3]' : ''}`} />
          {count > 0 && (
            <span className="absolute right-0.5 top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-bold text-white">
              {count}
            </span>
          )}
          <span className={tipCls}>{label}</span>
        </>
      )}
    </NavLink>
  )
}

export default function Layout() {
  const { user, logout, toast, setToast, live, alertTick } = useStore()
  // Jumlah alert Kritis terbuka untuk badge di ikon Daftar Alert
  const dash = useApi(api.dashboard, [alertTick], { interval: 30000 })
  const st = dash.data?.stats
  const settings = isAdmin(user) ? adminMenu : []

  // Toast hilang otomatis setelah 8 detik
  useEffect(() => {
    if (!toast) return
    const hide = setTimeout(() => setToast(null), 8000)
    return () => clearTimeout(hide)
  }, [toast, setToast])

  if (!user) return <Navigate to="/" replace />

  return (
    <div className="min-h-screen px-4 pb-24 sm:px-5 md:pb-6">
      {/* Bar atas */}
      <header className="flex h-16 items-center justify-between gap-3 sm:h-[88px]">
        <Link to="/dashboard" className="flex items-center gap-2.5 font-display text-2xl font-semibold tracking-tight">
          <Logo className="h-9 w-9 sm:h-10 sm:w-10" />
          <span className="hidden sm:inline">SiberSentri</span>
        </Link>

        <div className="flex items-center gap-2 sm:gap-3">
          <span
            className={`hidden items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium lg:flex ${live ? 'bg-green-50 text-green-700' : 'bg-slate-100 text-slate-500'}`}
            title={live ? 'Alert baru tampil langsung (real-time)' : 'Menyambungkan ulang; data diperbarui berkala'}
          >
            <span className={`h-1.5 w-1.5 rounded-full ${live ? 'bg-green-500' : 'bg-slate-400'}`} />
            {live ? 'Real-time' : 'Menyambungkan'}
          </span>
          <ThemeToggle />
          <NotificationBell />
          <div className="ml-1 flex items-center gap-3 sm:ml-2">
            <div className="hidden text-right xl:block">
              <p className="text-sm font-semibold leading-tight">{user.name}</p>
              <p className="text-xs text-slate-500">{user.role}</p>
            </div>
            <span
              className="flex h-10 w-10 items-center justify-center rounded-full bg-highlight font-display text-sm font-semibold text-[#2e1065] sm:h-12 sm:w-12 sm:text-base"
              title={`${user.name} (${user.role})`}
            >
              {initials(user.name)}
            </span>
          </div>
        </div>
      </header>

      <div className="flex gap-6">
        {/* Sidebar (tablet dan desktop): panel ramping berisi ikon */}
        <aside className="sticky top-4 hidden h-[calc(100vh-120px)] max-h-[720px] w-[76px] shrink-0 flex-col items-center sidebar-bg rounded-[28px] border border-slate-200 py-6 md:flex dark:border-transparent">
          <nav className="flex flex-1 flex-col items-center gap-3">
            {menu.map((m) => (
              <SideLink key={m.to} to={m.to} label={m.label} Icon={m.Icon} count={m.badge ? st?.criticalOpen : 0} />
            ))}
          </nav>
          <div className="flex flex-col items-center gap-3">
            {settings.map((m) => (
              <SideLink key={m.to} to={m.to} label={m.label} Icon={m.Icon} />
            ))}
            <button
              onClick={logout}
              aria-label="Keluar"
              className="group relative flex h-11 w-11 items-center justify-center rounded-2xl text-slate-400 transition hover:text-slate-700"
            >
              <LogoutIcon className="h-[22px] w-[22px]" />
              <span className={tipCls}>Keluar</span>
            </button>
          </div>
        </aside>

        <main className="min-w-0 flex-1">
          <Outlet />
        </main>
      </div>

      {/* Navigasi bawah (mobile) */}
      <nav className="fixed inset-x-0 bottom-0 z-30 flex overflow-x-auto border-t border-slate-200 bg-surface px-1 pb-[env(safe-area-inset-bottom)] md:hidden">
        {[...menu, ...settings].map((m) => (
          <BottomLink key={m.to} {...m} count={m.badge ? st?.criticalOpen : 0} />
        ))}
        <button onClick={logout} className="flex min-w-[68px] flex-1 flex-col items-center gap-0.5 px-1 py-2 text-[10px] text-slate-500">
          <LogoutIcon className="h-5 w-5" />
          Keluar
        </button>
      </nav>

      {toast && (
        <div className="fixed inset-x-4 bottom-20 z-50 rounded-2xl border border-slate-200 bg-surface p-4 shadow-xl sm:inset-x-auto sm:right-6 sm:w-80 md:bottom-6">
          <div className="flex items-start justify-between">
            <p className="text-sm font-semibold">Alert {toast.severity} baru</p>
            <button onClick={() => setToast(null)} className="text-xs text-slate-400 hover:text-slate-600">{toast.ago} · tutup</button>
          </div>
          <p className="mt-1 text-xs text-slate-500">{toast.title.split(': ')[1]} terdeteksi pada {toast.app}</p>
          <Link to={`/alerts/${toast.alertId}`} onClick={() => setToast(null)} className="mt-2 inline-block text-xs font-medium text-brand-600">
            Lihat detail
          </Link>
        </div>
      )}
    </div>
  )
}

const shortLabel = { 'Aplikasi Terintegrasi': 'Aplikasi', 'Akun dan Audit Trail': 'Akun', 'Konfigurasi Notifikasi': 'Notifikasi', 'Daftar Alert': 'Alert' }

function BottomLink({ to, label, Icon, count }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        `relative flex min-w-[68px] flex-1 flex-col items-center gap-0.5 px-1 py-2 text-[10px] ${isActive ? 'font-semibold text-brand-600' : 'text-slate-500'}`
      }
    >
      <Icon className="h-5 w-5" />
      {shortLabel[label] ?? label}
      {count > 0 && (
        <span className="absolute right-3 top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-bold text-white">{count}</span>
      )}
    </NavLink>
  )
}

// Halaman khusus Admin: Analis diarahkan kembali ke dashboard
export function AdminOnly({ children }) {
  const { user } = useStore()
  if (!isAdmin(user)) return <Navigate to="/dashboard" replace />
  return children
}

// Judul halaman besar (seperti "Statistics" di referensi) + aksi halaman di kanan
export function PageHeader({ title, children }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-4 pb-5">
      <h1 className="text-2xl font-semibold leading-tight sm:text-[32px]">{title}</h1>
      {children && <div className="flex flex-wrap items-center gap-3">{children}</div>}
    </div>
  )
}

export function ErrorBox({ message, onRetry }) {
  return (
    <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-700">
      {message}
      {onRetry && <button onClick={onRetry} className="ml-2 font-medium underline">Coba lagi</button>}
    </div>
  )
}

export function ThemeToggle({ className = '' }) {
  const [theme, setTheme] = useTheme()
  const dark = theme === 'dark'
  return (
    <button
      onClick={() => setTheme(dark ? 'light' : 'dark')}
      className={`flex h-10 w-10 items-center justify-center rounded-2xl border border-slate-200 bg-surface sm:h-12 sm:w-12 text-slate-600 transition hover:text-brand-600 ${className}`}
      aria-label={dark ? 'Gunakan tema terang' : 'Gunakan tema gelap'}
      title={dark ? 'Tema terang' : 'Tema gelap'}
    >
      {dark ? <SunIcon /> : <MoonIcon />}
    </button>
  )
}

function NotificationBell() {
  const { notifications, markAllRead, markRead } = useStore()
  const [open, setOpen] = useState(false)
  const ref = useRef(null)
  const navigate = useNavigate()
  const unread = notifications.filter((n) => !n.read).length

  useEffect(() => {
    const close = (e) => ref.current && !ref.current.contains(e.target) && setOpen(false)
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [])

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen((o) => !o)}
        className={`relative flex h-10 w-10 items-center justify-center rounded-2xl border border-slate-200 transition sm:h-12 sm:w-12 ${open ? 'bg-brand-50 text-brand-600' : 'bg-surface text-slate-600 hover:text-brand-600'}`}
        aria-label="Notifikasi"
      >
        <BellIcon />
        {unread > 0 && (
          <span className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-bold text-white">
            {unread}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute -right-12 top-12 z-40 w-[min(20rem,calc(100vw-2rem))] overflow-hidden sm:right-0 sm:top-14 rounded-2xl border border-slate-200 bg-surface shadow-xl">
          <div className="flex items-center justify-between px-4 py-3">
            <p className="font-semibold">Notifikasi</p>
            <button onClick={markAllRead} className="text-xs font-medium text-brand-600">Tandai semua dibaca</button>
          </div>
          <div className="max-h-96 overflow-y-auto">
            {notifications.length === 0 && <p className="border-t border-slate-100 px-4 py-6 text-center text-xs text-slate-500">Belum ada notifikasi.</p>}
            {notifications.map((n) => (
              <button
                key={n.alertId}
                onClick={() => {
                  markRead(n.alertId)
                  setOpen(false)
                  navigate(`/alerts/${n.alertId}`)
                }}
                className={`block w-full border-t border-slate-100 px-4 py-3 text-left hover:bg-slate-50 ${n.read ? '' : 'bg-brand-50/50'}`}
              >
                <p className="text-sm font-semibold">{n.title}</p>
                <p className="mb-1.5 text-xs text-slate-500">{n.app} | {n.ago}</p>
                <SeverityBadge level={n.severity} />
              </button>
            ))}
          </div>
          <Link to="/alerts" onClick={() => setOpen(false)} className="block border-t border-slate-100 py-3 text-center text-sm font-medium text-brand-600 hover:bg-slate-50">
            Lihat semua alert
          </Link>
        </div>
      )}
    </div>
  )
}
