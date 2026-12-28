import { createAsyncThunk, createSlice } from '@reduxjs/toolkit'
import { fetchMe, logout as apiLogout } from '../../api/auth'
import { clearTokens, getToken } from '../../api/client'

export interface AuthUser {
  login: string
  name: string
  role: string
  isSuperuser: boolean
}

const STORAGE_KEY = 'dockrunner-auth-v1'

export function toAuthUser(login: string, role: string, isSuperuser?: boolean): AuthUser {
  const displayName = login.charAt(0).toUpperCase() + login.slice(1)
  return { login, role, name: displayName, isSuperuser: !!isSuperuser }
}

function loadStoredUser(): AuthUser | null {
  try {
    const storedJson = localStorage.getItem(STORAGE_KEY)
    if (storedJson) {
      return JSON.parse(storedJson) as AuthUser
    }
  } catch {
    // нет сохранённой сессии
  }
  return null
}

export function persistUser(user: AuthUser | null) {
  try {
    if (user) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(user))
    } else {
      localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    // localStorage недоступен
  }
}

interface AuthState {
  user: AuthUser | null
  initialized: boolean
  status: 'idle' | 'loading'
  error: string
}

const initialState: AuthState = {
  user: loadStoredUser(),
  initialized: false,
  status: 'idle',
  error: '',
}

export const restoreAuth = createAsyncThunk<AuthUser | null>('auth/restore', async () => {
  if (!getToken()) {
    return null
  }
  // access-токен мог протухнуть — всё равно идём в fetchMe:
  // apiRequest сам сделает refresh по 401 через Keycloak.
  try {
    const res = await fetchMe()
    const user = toAuthUser(res.data.login, res.data.role, res.data.is_superuser)
    persistUser(user)
    return user
  } catch {
    clearTokens()
    persistUser(null)
    return null
  }
})

export const logoutUser = createAsyncThunk<void>('auth/logout', async () => {
  // apiLogout чистит токены и уводит на logout Keycloak (редирект страницы).
  apiLogout()
  persistUser(null)
})

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    authCleared(state) {
      state.user = null
      state.initialized = true
      state.error = ''
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(restoreAuth.pending, (state) => {
        state.status = 'loading'
      })
      .addCase(restoreAuth.fulfilled, (state, action) => {
        state.status = 'idle'
        state.initialized = true
        state.user = action.payload
      })
      .addCase(restoreAuth.rejected, (state) => {
        state.status = 'idle'
        state.initialized = true
      })
      .addCase(logoutUser.fulfilled, (state) => {
        state.user = null
        state.initialized = true
      })
  },
})

export const { authCleared } = authSlice.actions

export default authSlice.reducer
