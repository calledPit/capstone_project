import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Logo, MailIcon, LockIcon } from '../components/Icons'
import { ThemeToggle } from '../components/Layout'
import { Checkbox } from '../components/ui'
import { api } from '../api'
import { useStore } from '../data/store'

// Login dua panel: panel kiri berisi heksagon terbuka bertingkat yang diturunkan dari bingkai logo
// (dua garis ungu bersudut dengan celah di dua sudut), panel kanan berisi form.
// Tanpa login SSO dan tanpa daftar akun: akun dibuat oleh admin perusahaan.

const fieldCls =
  // Warna netral: saat diisi/fokus hanya garis tepinya sedikit lebih gelap, tanpa warna ungu
  'flex items-center gap-2.5 rounded-xl border border-slate-200 bg-surface px-3.5 text-slate-400 transition focus-within:border-slate-400'
const inputCls = 'h-11 w-full bg-transparent text-sm text-slate-900 outline-none placeholder:text-slate-400'

// Titik sudut heksagon tegak (sudut atas di -90 derajat), searah jarum jam.
function hexPoints(cx, cy, r) {
  return Array.from({ length: 6 }, (_, i) => {
    const a = ((-90 + i * 60) * Math.PI) / 180
    return [cx + r * Math.cos(a), cy + r * Math.sin(a)]
  })
}
const lerp = (a, b, t) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t]
const toPath = (pts) => 'M' + pts.map((p) => p.map((n) => n.toFixed(1)).join(' ')).join(' L')

// Heksagon terbuka seperti bingkai logo: sisi kanan-atas ungu tua, sisi kiri-bawah ungu muda,
// dipisahkan celah di sudut kiri-atas dan kanan-bawah.
function OpenHex({ cx, cy, r, w, dark = '#7c3aed', light = '#a78bfa', opacity = 1 }) {
  const [v0, v1, v2, v3, v4, v5] = hexPoints(cx, cy, r)
  const darkPath = toPath([lerp(v5, v0, 0.22), v0, v1, lerp(v1, v2, 0.78)])
  const lightPath = toPath([lerp(v5, v4, 0.1), v4, v3, lerp(v3, v2, 0.72)])
  return (
    <g fill="none" strokeWidth={w} strokeLinejoin="miter" strokeLinecap="butt" opacity={opacity}>
      <path d={darkPath} stroke={dark} />
      <path d={lightPath} stroke={light} />
    </g>
  )
}

function BrandPanel() {
  // Garis grid isometrik tipis (30 derajat) sebagai tekstur, mengikuti sudut heksagon
  const grid = []
  for (let i = -12; i <= 24; i++) {
    const x = i * 46
    grid.push(<line key={`a${i}`} x1={x} y1={0} x2={x + 700 * 0.577} y2={700} />)
    grid.push(<line key={`b${i}`} x1={x} y1={0} x2={x - 700 * 0.577} y2={700} />)
  }
  return (
    <div className="relative hidden overflow-hidden rounded-[22px] bg-[#120a22] lg:block">
      <svg className="absolute inset-0 h-full w-full" viewBox="0 0 460 640" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
        <defs>
          <radialGradient id="glow" cx="0.65" cy="0.39" r="0.7">
            <stop offset="0" stopColor="#4c1d95" />
            <stop offset="0.55" stopColor="#24124a" />
            <stop offset="1" stopColor="#120a22" />
          </radialGradient>
          <linearGradient id="fade" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stopColor="#120a22" stopOpacity="0" />
            <stop offset="0.45" stopColor="#120a22" stopOpacity="0.85" />
            <stop offset="1" stopColor="#120a22" />
          </linearGradient>
        </defs>
        <rect width="460" height="640" fill="url(#glow)" />
        <g stroke="#a78bfa" strokeWidth="0.6" opacity="0.07">{grid}</g>

        {/* Heksagon terbuka bertingkat dengan satu pusat, seperti gelombang radar pemantauan.
            Makin ke luar makin tipis dan pudar; bagian kanan terpotong tepi panel. */}
        <OpenHex cx={300} cy={250} r={250} w={10} dark="#5b21b6" light="#6d28d9" opacity={0.35} />
        <OpenHex cx={300} cy={250} r={196} w={16} dark="#6d28d9" light="#7c3aed" opacity={0.55} />
        <OpenHex cx={300} cy={250} r={142} w={22} opacity={0.8} />
        <OpenHex cx={300} cy={250} r={88} w={28} />
        <OpenHex cx={300} cy={250} r={36} w={14} dark="#c4b5fd" light="#ddd6fe" />
        {/* Gelapkan bagian bawah agar teks tetap terbaca */}
        <rect y="380" width="460" height="260" fill="url(#fade)" />
      </svg>

      <div className="relative flex h-full flex-col justify-between p-8 text-white">
        <div className="flex items-center gap-2.5">
          <Logo className="h-8 w-8" />
          <span className="font-display text-lg font-semibold tracking-tight">SiberSentri</span>
        </div>
        <p className="font-mono text-[11px] uppercase tracking-wider text-white/50">Copyright @2026</p>
      </div>
    </div>
  )
}

export default function Login() {
  const navigate = useNavigate()
  const { setUser } = useStore()
  const [email, setEmail] = useState('raka@perusahaan.com')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(true)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const submit = async (e) => {
    e.preventDefault()
    if (!email || !password) return setError('Email dan password wajib diisi.')
    setLoading(true)
    setError('')
    try {
      const { user, token } = await api.login(email, password)
      setUser(user, token)
      navigate('/dashboard')
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center px-4 py-8">
      <div className="grid w-full max-w-[960px] rounded-[30px] border border-slate-200 bg-surface p-2.5 shadow-2xl shadow-black/10 lg:min-h-[600px] lg:grid-cols-[1fr_1.05fr]">
        <BrandPanel />

        <div className="relative flex flex-col justify-center px-6 py-10 sm:px-12">
          <ThemeToggle className="absolute right-3 top-3" />

          {/* Logo hanya tampil di layar kecil, saat panel kiri disembunyikan */}
          <div className="mb-8 flex items-center gap-2.5 lg:hidden">
            <Logo className="h-9 w-9" />
            <span className="font-display text-2xl font-semibold tracking-tight">SiberSentri</span>
          </div>

          <form onSubmit={submit} className="mx-auto w-full max-w-[360px]">
            <h1 className="font-display text-[34px] font-semibold leading-tight tracking-tight">Selamat datang</h1>
            <p className="mt-1.5 text-sm text-slate-500">Masuk ke SiberSentri</p>

            <label htmlFor="email" className="mb-1.5 mt-8 block text-sm font-medium">Email</label>
            <div className={fieldCls}>
              <input id="email" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="nama@perusahaan.com" className={inputCls} />
              <MailIcon />
            </div>

            <label htmlFor="password" className="mb-1.5 mt-4 block text-sm font-medium">Password</label>
            <div className={fieldCls}>
              <input
                id="password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Password Anda"
                className={inputCls}
              />
              <LockIcon />
            </div>

            <div className="mt-3 flex items-center justify-between">
              <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600">
                <Checkbox checked={remember} onChange={setRemember} /> Ingat saya
              </label>
              <a href="#" onClick={(e) => e.preventDefault()} className="text-xs font-medium text-brand-600 hover:underline">Lupa password?</a>
            </div>

            {error && <p className="mt-4 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">{error}</p>}

            <button
              type="submit"
              disabled={loading}
              className="mt-6 h-12 w-full rounded-full bg-brand-600 text-sm font-semibold text-on-brand transition hover:bg-brand-700 disabled:opacity-60"
            >
              {loading ? 'Memeriksa…' : 'Masuk'}
            </button>          </form>
        </div>
      </div>
    </div>
  )
}
