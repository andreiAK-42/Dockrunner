import { apiRequest, clearTokens } from './client'
import { logoutRedirect } from './keycloak'

export interface AuthUser {
  id: string
  login: string
  role: string
  is_superuser?: boolean
}

// Вход/refresh живут в Keycloak (api/keycloak.ts); бэкенд отдаёт только профиль.
export function fetchMe() {
  return apiRequest<{ data: AuthUser }>('/api/v1/auth/me')
}

export function logout() {
  clearTokens()
  logoutRedirect()
}
