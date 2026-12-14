import { useEffect, useState } from 'react'
import { PageHeader, ErrorBox } from '../components/Layout'
import { Button, Card, Th, Td, Toggle } from '../components/ui'
import { api, useApi } from '../api'
import { isAdmin, useStore } from '../data/store'

// LLM-01 dataset, LLM-02 deteksi dengan LLM lokal, LLM-04 evaluasi model (akurasi, recall, latensi).

const inputCls =
  'w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100 disabled:bg-slate-50 disabled:text-slate-500'

const pct = (v) => `${(v * 100).toFixed(1).replace('.', ',')}%`
const ms = (v) => (v < 1 ? '< 1 ms' : `${v.toLocaleString('id-ID', { maximumFractionDigits: 1 })} ms`)

function Metric({ label, value, hint }) {
  return (
    <div className="rounded-xl border border-slate-200 p-4">
      <p className="text-xs text-slate-500">{label}</p>
      <p className="mt-1 text-2xl font-bold tabular-nums">{value}</p>
      {hint && <p className="mt-0.5 text-xs text-slate-500">{hint}</p>}
    </div>
  )
}

function LLMSettings({ llm, admin, onSaved }) {
  const [form, setForm] = useState(llm)
  const [busy, setBusy] = useState('')
  const [msg, setMsg] = useState({ text: '', error: false })
  useEffect(() => setForm(llm), [llm])

  const act = async (kind) => {
    setBusy(kind)
    setMsg({ text: '', error: false })
    try {
      if (kind === 'test') {
        const r = await api.testModel(form)
        setMsg({ text: `Terhubung. Contoh SQL injection dikenali sebagai ${r.type}${r.riskScore ? ` (risiko ${r.riskScore})` : ''} dalam ${r.latencyMs} ms.`, error: false })
      } else {
        await api.updateModelConfig(form)
        setMsg({ text: 'Konfigurasi disimpan.', error: false })
        onSaved()
      }
    } catch (e) {
      setMsg({ text: e.message, error: true })
    } finally {
      setBusy('')
    }
  }

  return (
    <Card title="Model LLM lokal">
      <div className="mb-4 flex items-center justify-between gap-4 rounded-xl border border-slate-200 p-3">
        <div>
          <p className="text-sm font-semibold">Gunakan LLM untuk klasifikasi</p>
          <p className="text-xs text-slate-500">Jika nonaktif atau gagal, aturan cadangan dipakai.</p>
        </div>
        <Toggle checked={form.enabled} disabled={!admin} label="Gunakan LLM" onChange={(enabled) => setForm({ ...form, enabled })} />
      </div>
      <label className="mb-1 block text-xs font-medium">URL server Ollama</label>
      <input value={form.url} disabled={!admin} onChange={(e) => setForm({ ...form, url: e.target.value })} className={`${inputCls} mb-3 font-mono`} placeholder="http://127.0.0.1:11434" />
      <label className="mb-1 block text-xs font-medium">Nama model</label>
      <input value={form.model} disabled={!admin} onChange={(e) => setForm({ ...form, model: e.target.value })} className={`${inputCls} font-mono`} placeholder="qwen2.5:3b" />
      {msg.text && <p className={`mt-3 text-xs ${msg.error ? 'text-red-600' : 'text-green-700'}`}>{msg.text}</p>}
      {admin ? (
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button variant="outline" onClick={() => act('test')} disabled={!!busy || !form.url || !form.model}>
            {busy === 'test' ? 'Menguji…' : 'Uji koneksi'}
          </Button>
          <Button onClick={() => act('save')} disabled={!!busy}>{busy === 'save' ? 'Menyimpan…' : 'Simpan'}</Button>
        </div>
      ) : (
        <p className="mt-3 text-xs text-slate-500">Hanya Admin yang dapat mengubah konfigurasi model.</p>
      )}
    </Card>
  )
}

function Evaluation({ ev }) {
  const short = { 'SQL Injection': 'SQLi', 'Credential Stuffing': 'Cred. Stuff.', 'Path Traversal': 'Traversal', 'Command Injection': 'Cmd Inj.', 'Request Flooding': 'Flooding', 'Akses Tidak Sah': 'Akses TS', 'Brute Force': 'Brute F.' }
  return (
    <>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        <Metric label="Akurasi" value={pct(ev.accuracy)} hint={`${ev.samples} sampel`} />
        <Metric label="Recall rata-rata" value={pct(ev.macroRecall)} hint="Rata-rata per jenis" />
        <Metric label="Serangan terdeteksi" value={pct(ev.attackRecall)} hint="Jenis apa pun" />
        <Metric label="False positive" value={pct(ev.falsePositive)} hint="Normal dianggap serangan" />
        <Metric label="Latensi" value={ms(ev.latencyAvgMs)} hint={`p95 ${ms(ev.latencyP95Ms)}`} />
      </div>
      <p className="mt-3 text-xs text-slate-500">
        Dijalankan {ev.runAt} oleh {ev.runBy} · Mesin: {ev.engine}
        {ev.llmErrors > 0 && <span className="text-orange-600"> · {ev.llmErrors} panggilan LLM gagal ({ev.lastLlmError}), memakai aturan cadangan</span>}
      </p>

      <div className="mt-5 grid gap-5 xl:grid-cols-2">
        <div>
          <p className="mb-2 text-sm font-semibold">Metrik per jenis</p>
          <div className="overflow-x-auto rounded-xl border border-slate-200">
            <table className="w-full min-w-[420px]">
              <thead className="bg-slate-50"><tr><Th>Jenis</Th><Th className="text-right">Precision</Th><Th className="text-right">Recall</Th><Th className="text-right">F1</Th><Th className="text-right">Sampel</Th></tr></thead>
              <tbody>
                {ev.classes.map((c) => (
                  <tr key={c.label} className="border-t border-slate-100">
                    <Td className="font-medium">{c.label}</Td>
                    <Td className="text-right tabular-nums">{pct(c.precision)}</Td>
                    <Td className={`text-right tabular-nums ${c.recall < 0.9 ? 'font-semibold text-orange-600' : ''}`}>{pct(c.recall)}</Td>
                    <Td className="text-right tabular-nums">{pct(c.f1)}</Td>
                    <Td className="text-right tabular-nums text-slate-500">{c.support}</Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
        <div>
          <p className="mb-2 text-sm font-semibold">Confusion matrix <span className="font-normal text-slate-500">(baris: label asli, kolom: prediksi)</span></p>
          <div className="overflow-x-auto rounded-xl border border-slate-200">
            <table className="w-full min-w-[560px] text-xs">
              <thead className="bg-slate-50">
                <tr>
                  <th className="px-2 py-2" />
                  {ev.labels.map((l) => <th key={l} className="px-1.5 py-2 text-center font-semibold text-slate-500">{short[l] ?? l}</th>)}
                </tr>
              </thead>
              <tbody>
                {ev.confusion.map((row, i) => (
                  <tr key={ev.labels[i]} className="border-t border-slate-100">
                    <td className="whitespace-nowrap px-2 py-1.5 font-medium">{short[ev.labels[i]] ?? ev.labels[i]}</td>
                    {row.map((n, j) => (
                      <td
                        key={j}
                        className={`px-1.5 py-1.5 text-center tabular-nums ${n === 0 ? 'text-slate-300' : i === j ? 'bg-brand-50 font-semibold text-brand-700' : 'bg-red-50 font-semibold text-red-700'}`}
                      >
                        {n}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <p className="mb-2 mt-5 text-sm font-semibold">Sampel yang salah diklasifikasi ({ev.errors.length})</p>
      {ev.errors.length === 0 ? (
        <p className="text-sm text-slate-500">Semua sampel diklasifikasi dengan benar.</p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-slate-200">
          <table className="w-full min-w-[640px]">
            <thead className="bg-slate-50"><tr><Th>ID</Th><Th>Input</Th><Th>Seharusnya</Th><Th>Prediksi</Th></tr></thead>
            <tbody>
              {ev.errors.map((e) => (
                <tr key={e.id} className="border-t border-slate-100">
                  <Td className="font-mono text-xs">{e.id}</Td>
                  <Td className="max-w-[360px] truncate font-mono text-xs" title={e.input}>{e.input}</Td>
                  <Td>{e.expected}</Td>
                  <Td className="font-medium text-red-600">{e.predicted}</Td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

export default function ModelAI() {
  const { user } = useStore()
  const admin = isAdmin(user)
  const model = useApi(api.model, [])
  const [running, setRunning] = useState(false)
  const [error, setError] = useState('')
  const d = model.data

  const evaluate = async () => {
    setRunning(true)
    setError('')
    try {
      await api.evaluateModel()
      model.reload()
    } catch (e) {
      setError(e.message)
    } finally {
      setRunning(false)
    }
  }

  if (model.error) return (<><PageHeader title="Model AI" /><ErrorBox message={model.error} onRetry={model.reload} /></>)

  const llmOn = d?.llm.enabled && d?.llm.url && d?.llm.model
  return (
    <>
      <PageHeader title="Model AI" />
      <div className="space-y-5 pb-8">
        <div className="grid gap-5 xl:grid-cols-[1fr_1.4fr]">
          {d && <LLMSettings llm={d.llm} admin={admin} onSaved={model.reload} />}
          <Card title="Status deteksi">
            {!d ? <div className="h-40 animate-pulse rounded bg-slate-100" /> : (
              <>
                <div className="grid gap-3 sm:grid-cols-2">
                  <Metric label="Mesin klasifikasi" value={llmOn ? 'LLM lokal' : 'Aturan cadangan'} hint={llmOn ? `${d.llm.model}, aturan sebagai cadangan` : 'Pola regex dan ambang waktu'} />
                  <Metric label="Dataset evaluasi" value={`${d.dataset.samples} sampel`} hint={d.dataset.file} />
                </div>
                <p className="mb-2 mt-4 text-xs font-medium text-slate-500">Sebaran label dataset</p>
                <div className="flex flex-wrap gap-1.5">
                  {d.dataset.labels.map((l) => (
                    <span key={l} className="rounded-full bg-slate-100 px-2.5 py-1 text-xs">{l} <b className="tabular-nums">{d.dataset.byLabel[l] ?? 0}</b></span>
                  ))}
                </div>
                <p className="mt-4 text-xs text-slate-500">
                  Brute Force, Credential Stuffing, dan Request Flooding selalu dideteksi aturan karena dikenali dari rangkaian event, bukan satu event.
                </p>
              </>
            )}
          </Card>
        </div>

        <Card
          title="Evaluasi model"
          right={<Button onClick={evaluate} disabled={running || !d}>{running ? 'Mengevaluasi…' : 'Jalankan evaluasi'}</Button>}
        >
          {error && <p className="mb-3 text-xs text-red-600">{error}</p>}
          {d?.evaluation ? <Evaluation ev={d.evaluation} /> : (
            <p className="text-sm text-slate-500">Belum ada hasil evaluasi. Jalankan evaluasi untuk mengukur akurasi, recall, dan latensi pada dataset.</p>
          )}
        </Card>
      </div>
    </>
  )
}
