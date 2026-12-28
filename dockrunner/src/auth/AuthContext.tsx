import { useCallback } from 'react'
import { useAppDispatch, useAppSelector } from '../store/hooks'
import { logoutUser, type AuthUser } from '../store/slices/authSlice'
import { startLogin } from '../api/keycloak'

export type { AuthUser as User }

interface AuthValue {
  isAuthenticated: boolean
  user: AuthUser | null
  login: () => void
  logout: () => void
}

/**
 * Auth state lives in Redux. The hook keeps the previous `useAuth()` API so
 * components do not need to know about the store shape.
 * Вход — редирект на форму Keycloak (OIDC PKCE), не локальная форма.
 */
export function useAuth(): AuthValue {
  const dispatch = useAppDispatch()
  const user = useAppSelector((state) => state.auth.user)

  const login = useCallback(() => {
    void startLogin()
  }, [])

  const logout = useCallback(() => {
    void dispatch(logoutUser())
  }, [dispatch])

  return {
    isAuthenticated: user !== null,
    user,
    login,
    logout,
  }
}
