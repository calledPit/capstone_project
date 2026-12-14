import { Link, useNavigate } from 'react-router-dom'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Button, Card, Th, Td } from '../components/ui'
import { api, useApi } from '../api'
import { methodLabel } from '../data/constants'
import { isAdmin, useStore } from '../data/store'

export default function Applications() {
  const navigate = useNavigate()
  const { user, alertTick } = useStore()
  const admin = isAdmin(user)
  const apps = useApi(api.applications, [alertTick], { interval: 10000 })
  const events = useApi(() => api.events({ limit: 15 }), [alertTick], { interval: 10000 })
  const list = apps.data ?? []

  return (
    <>
      <PageHeader title="Aplikasi Terintegrasi">
        {admin && <Button onClick={() => navigate('/applications/new')}>+ Tambah Aplikasi</Button>}
      </PageHeader>

      <div className="space-y-5 pb-8">
        {apps.error ? (
          <ErrorBox message={apps.error} onRetry={apps.reload} />
        ) : (
          <Card title="Daftar aplikasi" right={<span className="text-xs text-slate-500">{list.length} aplikasi</span>}>
            <div className="overflow-x-auto"><table className="w-full min-w-[640px]">
              <thead className="bg-slate-50">
                <tr><Th>Aplikasi</Th><Th>Metode integrasi</Th><Th>Koneksi</Th><Th>Event terakhir</Th><Th>Event hari ini</Th><Th /></tr>
              </thead>
              <tbody>
                {list.map((a) => (
                  <tr key={a.id} className="border-t border-slate-100">
                    <Td>
                      <p className="font-semibold">{a.name}</p>
                      <p className="text-xs text-slate-500">{a.desc}</p>
                    </Td>
                    <Td>{methodLabel[a.method]}</Td>
                    <Td className={a.connected ? '' : 'font-semibold text-red-600'}>{a.connected ? 'Terhubung' : 'Terputus'}</Td>
                    <Td className="text-slate-500">{a.lastEvent}</Td>
                    <Td>{a.eventsToday.toLocaleString('id-ID')}</Td>
                    <Td>{admin && <Link to={`/applications/${a.id}`} className="font-medium text-brand-600">Kelola</Link>}</Td>
                  </tr>
                ))}
                {apps.loading && !apps.data && (
                  <tr><Td colSpan={6} className="py-8 text-center text-slate-400">Memuat…</Td></tr>
                )}
              </tbody>
            </table></div>
          </Card>
        )}

        <Card title="Log event terbaru" right={<span className="text-xs text-slate-500">{events.data?.total ?? 0} event tersimpan</span>}>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[720px]">
              <thead className="bg-slate-50">
                <tr><Th>Waktu</Th><Th>Aplikasi</Th><Th>Request</Th><Th>Sumber IP</Th><Th>Hasil</Th></tr>
              </thead>
              <tbody>
                {(events.data?.items ?? []).map((e) => (
                  <tr key={e.id} className="border-t border-slate-100">
                    <Td className="whitespace-nowrap text-slate-500">{e.time}</Td>
                    <Td>{e.app}</Td>
                    <Td className="max-w-[320px]">
                      <p className="truncate font-mono text-xs">{e.method || e.event} {e.path}</p>
                      {e.payload && <p className="truncate font-mono text-xs text-slate-500">{e.payload}</p>}
                    </Td>
                    <Td className="font-mono text-xs">{e.ip || '-'}</Td>
                    <Td>
                      {e.alertId ? (
                        <Link to={`/alerts/${e.alertId}`} className="font-medium text-red-600 hover:underline">{e.label}</Link>
                      ) : (
                        <span className="text-slate-500">Normal</span>
                      )}
                    </Td>
                  </tr>
                ))}
                {events.data && events.data.items.length === 0 && (
                  <tr><Td colSpan={5} className="py-8 text-center text-slate-500">Belum ada event. Event dari aplikasi yang terhubung akan tampil di sini.</Td></tr>
                )}
              </tbody>
            </table>
          </div>
        </Card>
      </div>
    </>
  )
}
