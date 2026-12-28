import { apiRequest } from './client'

export function deleteUser(id: string) {
  return apiRequest<void>(`/api/v1/users/${id}`, { method: 'DELETE' })
}
