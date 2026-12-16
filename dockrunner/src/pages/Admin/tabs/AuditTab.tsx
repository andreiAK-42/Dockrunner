import { useCallback, useEffect, useState } from 'react'
import { Button, Card, CardContent, Chip, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography } from '@mui/material'
import { RefreshCw } from 'lucide-react'
import { fetchAuditEvents } from '../../../api/admin'
import type { AuditEvent } from '../../../api/admin'

const PAGE_SIZE = 50

function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('ru-RU')
}

export default function AuditTab() {
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [actor, setActor] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback((p: number, actorFilter: string) => {
    setLoading(true)
    fetchAuditEvents(actorFilter.trim(), p, PAGE_SIZE)
      .then(({ data, total: t }) => {
        setEvents(data)
        setTotal(t)
        setError('')
      })
      .catch(() => setError('Не удалось загрузить журнал аудита'))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    // Загрузка при монтировании вкладки — синхронизация с внешним API.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    load(1, '')
  }, [load])

  const applyFilter = () => {
    setPage(1)
    load(1, actor)
  }

  const changePage = (p: number) => {
    setPage(p)
    load(p, actor)
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <Card>
      <CardContent>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2} sx={{ mb: 2, alignItems: { sm: 'center' } }}>
          <Typography variant="h6" sx={{ fontWeight: 700, flexGrow: 1 }}>Журнал действий</Typography>
          <TextField
            size="small"
            label="Фильтр по логину"
            value={actor}
            onChange={(e) => setActor(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') applyFilter() }}
            sx={{ minWidth: 200 }}
          />
          <Button variant="outlined" onClick={applyFilter} disabled={loading}>Применить</Button>
          <Button startIcon={<RefreshCw size={14} />} onClick={() => load(page, actor)} disabled={loading}>Обновить</Button>
        </Stack>
        {error && <Typography color="error" sx={{ mb: 1 }}>{error}</Typography>}
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Время</TableCell>
                <TableCell>Пользователь</TableCell>
                <TableCell>Действие</TableCell>
                <TableCell>Объект</TableCell>
                <TableCell>IP</TableCell>
                <TableCell>Результат</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {events.map((e) => (
                <TableRow key={e.id} hover>
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>{formatTime(e.created_at)}</TableCell>
                  <TableCell>{e.actor_login || '—'}</TableCell>
                  <TableCell><Typography variant="caption" sx={{ fontFamily: 'monospace' }}>{e.action}</Typography></TableCell>
                  <TableCell>
                    {e.target_type || '—'}
                    {e.target_id && <Typography variant="caption" color="text.secondary" sx={{ display: 'block', fontFamily: 'monospace' }}>{e.target_id.slice(0, 12)}</Typography>}
                  </TableCell>
                  <TableCell>{e.actor_ip || '—'}</TableCell>
                  <TableCell>
                    <Chip size="small" label={e.success ? 'успех' : 'отказ'} color={e.success ? 'success' : 'error'} variant="outlined" />
                  </TableCell>
                </TableRow>
              ))}
              {events.length === 0 && !loading && (
                <TableRow><TableCell colSpan={6} sx={{ textAlign: 'center', py: 3, color: 'text.secondary' }}>Нет записей</TableCell></TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
        <Stack direction="row" spacing={2} sx={{ mt: 2, alignItems: 'center', justifyContent: 'flex-end' }}>
          <Typography variant="body2" color="text.secondary">Всего: {total}</Typography>
          <Button size="small" disabled={page <= 1 || loading} onClick={() => changePage(page - 1)}>Назад</Button>
          <Typography variant="body2">{page} / {totalPages}</Typography>
          <Button size="small" disabled={page >= totalPages || loading} onClick={() => changePage(page + 1)}>Вперёд</Button>
        </Stack>
      </CardContent>
    </Card>
  )
}