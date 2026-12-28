import { useEffect, useRef } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Box, CircularProgress } from '@mui/material'
import { completeLogin } from '../../api/keycloak'
import { setTokens } from '../../api/client'
import { useAppDispatch } from '../../store/hooks'
import { restoreAuth } from '../../store/slices/authSlice'

// AuthCallback меняет code из Keycloak на токены и поднимает профиль.
export default function AuthCallback() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const dispatch = useAppDispatch()
  const started = useRef(false)

  useEffect(() => {
    if (started.current) {
      return
    }
    started.current = true

    const code = params.get('code')
    if (params.get('error') || !code) {
      navigate('/login?error=keycloak', { replace: true })
      return
    }

    completeLogin(code)
      .then((tok) => {
        setTokens(tok.access_token, tok.refresh_token, new Date(Date.now() + tok.expires_in * 1000).toISOString())
        return dispatch(restoreAuth()).unwrap()
      })
      .then(() => navigate('/dashboard', { replace: true }))
      .catch(() => navigate('/login?error=keycloak', { replace: true }))
  }, [params, navigate, dispatch])

  return (
    <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: '60vh' }}>
      <CircularProgress />
    </Box>
  )
}
