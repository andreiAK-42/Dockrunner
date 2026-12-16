import { Box, TextField, Button, Alert, Stack, Divider, Typography, FormControl, InputLabel, Select, MenuItem, Chip } from '@mui/material'
import { Copy, Lock } from 'lucide-react'
import EditableList from '../forms/EditableList'
import EnvRow, { type EnvRowData } from '../forms/EnvRow'
import VolumeRow, { type VolumeRowData } from '../forms/VolumeRow'
import type { ContainerSpec } from '../../api/containers'

interface LaunchParamsEditorProps {
  spec: ContainerSpec | null
  generatedDockerCmd: string
  envRows: EnvRowData[]
  volumeRows: VolumeRowData[]
  restartPolicy: string
  dirty: boolean
  applying: boolean
  onEnvChange: (index: number, patch: Partial<EnvRowData>) => void
  onEnvAdd: () => void
  onEnvRemove: (index: number) => void
  onVolumeChange: (index: number, patch: Partial<VolumeRowData>) => void
  onVolumeAdd: () => void
  onVolumeRemove: (index: number) => void
  onRestartChange: (policy: string) => void
  onApply: () => void
  onCopy: () => void
}

const RESTART_POLICIES = ['unless-stopped', 'always', 'on-failure', 'no']

export default function LaunchParamsEditor({
  spec,
  generatedDockerCmd,
  envRows,
  volumeRows,
  restartPolicy,
  dirty,
  applying,
  onEnvChange,
  onEnvAdd,
  onEnvRemove,
  onVolumeChange,
  onVolumeAdd,
  onVolumeRemove,
  onRestartChange,
  onApply,
  onCopy,
}: LaunchParamsEditorProps) {
  return (
    <Box>
      <Typography variant="h6" sx={{ fontWeight: 650, mb: 1, display: 'flex', alignItems: 'center', gap: 1 }}>
        Параметры запуска
      </Typography>
      <Alert severity="info" sx={{ mb: 2 }}>
        Менять можно только переменные окружения, тома и политику перезапуска.
        Образ, имя, порты и сеть задаются при деплое и не редактируются.
        Переменные окружения с корректными именами также передаются в сборку как build-args.
      </Alert>

      <Stack direction="row" spacing={1} sx={{ mb: 2, flexWrap: 'wrap', gap: 1 }}>
        <Chip icon={<Lock size={12} />} size="small" label={`Образ: ${spec?.image || '—'}`} variant="outlined" />
        <Chip icon={<Lock size={12} />} size="small" label={`Имя: ${spec?.name || '—'}`} variant="outlined" />
        <Chip icon={<Lock size={12} />} size="small" label={`Сеть: ${spec?.network || 'default'}`} variant="outlined" />
        {(spec?.ports ?? []).map((p) => (
          <Chip key={`${p.host}-${p.container}`} icon={<Lock size={12} />} size="small" label={`${p.host}→${p.container}`} variant="outlined" />
        ))}
      </Stack>

      <Stack spacing={2}>
        <Box>
          <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>Переменные окружения</Typography>
          <EditableList
            items={envRows}
            renderItem={(item, index, onUpdate, onRemove) => (
              <EnvRow row={item} index={index} onUpdate={onUpdate} onRemove={onRemove} isLast={index === envRows.length - 1} />
            )}
            onAdd={onEnvAdd}
            onRemove={onEnvRemove}
            onUpdate={onEnvChange}
            addButtonLabel="Добавить переменную"
            emptyMessage="Нет переменных окружения"
          />
        </Box>

        <Box>
          <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>Тома</Typography>
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1 }}>
            Имя именованного тома или путь внутри вашей папки на сервере (например data/db).
            Произвольные пути хоста недоступны.
          </Typography>
          <EditableList
            items={volumeRows}
            renderItem={(item, index, onUpdate, onRemove) => (
              <VolumeRow row={item} index={index} onUpdate={onUpdate} onRemove={onRemove} isLast={index === volumeRows.length - 1} />
            )}
            onAdd={onVolumeAdd}
            onRemove={onVolumeRemove}
            onUpdate={onVolumeChange}
            addButtonLabel="Добавить том"
            emptyMessage="Нет томов"
          />
        </Box>

        <FormControl size="small" sx={{ maxWidth: 260 }}>
          <InputLabel>Политика перезапуска</InputLabel>
          <Select value={restartPolicy} label="Политика перезапуска" onChange={(e) => onRestartChange(e.target.value)}>
            {RESTART_POLICIES.map((p) => <MenuItem key={p} value={p}>{p}</MenuItem>)}
          </Select>
        </FormControl>

        <Stack direction="row" spacing={1}>
          <Button
            size="small"
            variant="contained"
            onClick={onApply}
            disabled={applying || !dirty || !spec}
          >
            {applying ? 'Пересоздание…' : 'Применить и пересоздать'}
          </Button>
        </Stack>

        <Divider />

        <Box>
          <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>Команда запуска (справочно, только чтение)</Typography>
          <TextField
            fullWidth
            multiline
            minRows={2}
            maxRows={8}
            value={generatedDockerCmd}
            slotProps={{ input: { readOnly: true } }}
            sx={{ '& textarea': { fontFamily: 'monospace', fontSize: 12 } }}
          />
          <Button size="small" startIcon={<Copy size={14} />} onClick={onCopy} disabled={!generatedDockerCmd.trim()} sx={{ mt: 1 }}>
            Копировать команду
          </Button>
        </Box>
      </Stack>
    </Box>
  )
}