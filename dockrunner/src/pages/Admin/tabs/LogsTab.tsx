import { Box, Button, Card, CardContent, Grid, Stack, Typography } from '@mui/material'
import { Activity, ExternalLink, ScrollText, Terminal } from 'lucide-react'
import { BESZEL_URL, DOZZLE_URL } from '../../../config/appConfig'

interface ServiceCardProps {
  title: string
  description: string
  url: string
  icon: React.ReactNode
}

function ServiceCard({ title, description, url, icon }: ServiceCardProps) {
  return (
    <Card sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <CardContent sx={{ flexGrow: 1 }}>
        <Stack direction="row" spacing={1.5} sx={{ alignItems: 'center', mb: 1 }}>
          {icon}
          <Typography variant="h6">{title}</Typography>
        </Stack>
        <Typography color="text.secondary" sx={{ mb: 2 }}>{description}</Typography>
        <Button
          variant="contained"
          startIcon={<ExternalLink size={16} />}
          href={url}
          target="_blank"
          rel="noopener noreferrer"
        >
          Открыть Web UI
        </Button>
      </CardContent>
    </Card>
  )
}

export default function LogsTab() {
  return (
    <Box>
      <Stack spacing={1} sx={{ mb: 3 }}>
        <Typography variant="h5" sx={{ fontWeight: 700 }}>Мониторинг и логи</Typography>
        <Typography color="text.secondary">
          Метрики серверов и контейнеров — Beszel, live-логи контейнеров — Dozzle.
          Кто входил в систему и что делал — вкладка «Аудит».
        </Typography>
      </Stack>

      <Grid container spacing={3}>
        <Grid size={{ xs: 12, md: 6 }}>
          <ServiceCard
            title="Beszel"
            description="Метрики серверов: CPU, RAM, диск, сеть, статистика Docker-контейнеров, история и алерты."
            url={BESZEL_URL}
            icon={<Activity size={24} color="#1976d2" />}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <ServiceCard
            title="Dozzle"
            description="Live-логи контейнеров всех узлов в реальном времени, поиск и просмотр по нескольким хостам."
            url={DOZZLE_URL}
            icon={<Terminal size={24} color="#2e7d32" />}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <ServiceCard
            title="Аудит"
            description="Журнал действий пользователей: входы, операции с контейнерами, админ-действия. Открывается в соседней вкладке."
            url="#audit"
            icon={<ScrollText size={24} color="#ed6c02" />}
          />
        </Grid>
      </Grid>
    </Box>
  )
}