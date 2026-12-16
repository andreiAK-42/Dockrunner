import { apiRequest } from './client'

export interface PortSpec {
  host_port: number
  container_port: number
}

export interface VolumeSpec {
  name?: string
  host_path?: string
  container_path: string
}

export interface DetectedPort {
  container_port: number
  protocol: string
  source: string
  service?: string
}

export interface CheckStatus {
  id: string
  app_name: string
  repo_url: string
  node_id: string
  status: string
  detected_dockerfile: boolean
  compose_file: string
  services: string[]
  branches?: string[]
  detected_env_vars?: Record<string, string>
  detected_ports?: DetectedPort[]
  error: string
}

export interface PortMapping {
  host_port: number
  container_port: number
}

export interface MineContainer {
  id: string
  app_id: string
  app_name: string
  owner_login: string
  image: string
  status: string
  node_id: string
  node_ip?: string
  ports: PortMapping[]
  cpu_cores?: number
  memory_gb?: number
  disk_gb?: number
  expires_at?: string | null
  updated_at: string
}

export function fetchMine() {
  return apiRequest<{ data: MineContainer[] }>('/api/v1/containers/mine')
}

export interface BusyPort {
  port: number
  app_name: string
}

// Занятые порты узла по всем пользователям — чтобы не предлагать чужой порт.
export function fetchBusyPorts(nodeId: string) {
  return apiRequest<{ data: BusyPort[] }>(`/api/v1/containers/busy-ports?node_id=${encodeURIComponent(nodeId)}`)
}

export function fetchContainerLogs(id: string, tail = 10000) {
  return apiRequest<{ data: string }>(`/api/v1/containers/${id}/logs?tail=${tail}`)
}

export interface ContainerStats {
  cpu_percent: number
  mem_mb: number
}

export function fetchContainerStats(id: string) {
  return apiRequest<{ data: ContainerStats }>(`/api/v1/containers/${id}/stats`)
}

export interface ContainerSpecPort {
  host: number
  container: number
}

export interface ContainerSpecVolume {
  name?: string
  host_path?: string
  container_path: string
  read_only?: boolean
}

export interface ContainerSpec {
  id: string
  name: string
  image: string
  status: string
  ports: ContainerSpecPort[]
  volumes: ContainerSpecVolume[]
  env: Record<string, string> | null
  // Build args are the deployment env vars that Docker accepts as ARG values.
  // They are shown in the launch row but applied only during a rebuild.
  build_args?: Record<string, string> | null
  entrypoint?: string[]
  cmd?: string[]
  restart_policy?: string
  network?: string
  working_dir?: string
  user?: string
}

// Разные источники spec отдают порты/тома по-разному: живой агент —
// {host, container}, а фолбэк бэкенда из БД — {host_port, container_port}.
// Приводим всё к единому виду, чтобы UI не показывал "undefined → undefined".
interface RawSpecPort {
  host?: number
  container?: number
  host_port?: number
  container_port?: number
}

interface RawSpecVolume {
  name?: string | null
  host_path?: string | null
  container_path?: string | null
  read_only?: boolean
}

interface RawContainerSpec extends Omit<ContainerSpec, 'ports' | 'volumes'> {
  ports?: RawSpecPort[] | null
  volumes?: RawSpecVolume[] | null
}

function normalizeSpecPorts(raw: RawSpecPort[] | null | undefined): ContainerSpecPort[] {
  if (!Array.isArray(raw)) return []
  return raw
    .map((port) => ({
      host: port.host ?? port.host_port ?? 0,
      container: port.container ?? port.container_port ?? 0,
    }))
    .filter((port) => port.host > 0 && port.container > 0)
}

function normalizeSpecVolumes(raw: RawSpecVolume[] | null | undefined): ContainerSpecVolume[] {
  if (!Array.isArray(raw)) return []
  return raw
    .filter((volume) => typeof volume.container_path === 'string' && volume.container_path !== '')
    .map((volume) => ({
      name: volume.name ?? undefined,
      host_path: volume.host_path ?? undefined,
      container_path: volume.container_path as string,
      read_only: volume.read_only,
    }))
}

function normalizeContainerSpec(raw: RawContainerSpec): ContainerSpec {
  return {
    ...raw,
    ports: normalizeSpecPorts(raw.ports),
    volumes: normalizeSpecVolumes(raw.volumes),
  }
}

export async function fetchContainerSpec(id: string) {
  const res = await apiRequest<{ data: RawContainerSpec }>(`/api/v1/containers/${id}/spec`)
  return { ...res, data: normalizeContainerSpec(res.data) }
}

export function checkRepository(payload: { app_name: string; repo_url: string; node_id: string; branch: string }) {
  return apiRequest<{ data: CheckStatus }>('/api/v1/containers/check', {
    method: 'POST',
    body: payload,
  })
}

export function fetchCheck(id: string) {
  return apiRequest<{ data: CheckStatus }>(`/api/v1/containers/check/${id}`)
}

export function runContainer(payload: {
  app_name: string
  repo_url?: string
  image?: string
  container_name?: string
  node_id: string
  ports: PortSpec[]
  volumes: VolumeSpec[]
  env: Record<string, string>
  entrypoint?: string[]
  cmd?: string[]
  restart_policy?: string
  network?: string
  working_dir?: string
  user?: string
  build_mode?: 'dockerfile' | 'compose'
  branch?: string
  services?: string[]
}) {
  return apiRequest<{ data: { deployment_id: string } }>('/api/v1/containers/run', {
    method: 'POST',
    body: payload,
  })
}

export function refreshContainerByApp(app_name: string) {
  return apiRequest<{ data: { deployment_id: string } }>('/api/v1/containers/refresh', {
    method: 'POST',
    body: { app_name },
  })
}

export function removeContainer(id: string, force = false) {
  return apiRequest<{ data: { message: string } }>(`/api/v1/containers/${id}${force ? '?force=true' : ''}`, {
    method: 'DELETE',
  })
}

export function startContainer(id: string) {
  return apiRequest<{ data: { message: string } }>(`/api/v1/containers/${id}/start`, {
    method: 'POST',
  })
}

export function stopContainer(id: string) {
  return apiRequest<{ data: { message: string } }>(`/api/v1/containers/${id}/stop`, {
    method: 'POST',
  })
}

export function fetchBuildLog(id: string) {
  return apiRequest<{ data: string }>(`/api/v1/containers/${id}/build-log`)
}

// Изменяемые параметры запуска: только env, тома и политика перезапуска.
// Образ/имя/порты/сеть/entrypoint/cmd пользователю недоступны.
export interface LaunchParams {
  env: Record<string, string>
  volumes: { name?: string; host_path?: string; container_path: string }[]
  restart_policy: string
}

export function applyContainerParams(id: string, params: LaunchParams) {
  return apiRequest<{ ok: boolean; container_id: string; status: string }>(`/api/v1/containers/${id}/recreate`, {
    method: 'POST', body: params,
  })
}
