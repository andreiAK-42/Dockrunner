import { Box, Button, Card, CardContent, Typography, Stack, Alert } from '@mui/material'
import { Server, LogIn } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { useAuth } from '../../auth/AuthContext'
import styles from './Login.module.scss'

export default function Login() {
  const [params] = useSearchParams()
  const error = params.get('error')
  const { login } = useAuth()

  return (
    <Box className={styles.page}>
      <Card className={styles.card}>
        <CardContent className={styles.card__content}>
          <Stack spacing={1.5} className={styles.brand} sx={{ alignItems: 'center' }}>
            <Link to="/" aria-label="На главную">
              <Box className={styles.brand__logo}><Server size={24} /></Box>
            </Link>
            <Typography variant="h5" className={styles.brand__title}>Добро пожаловать</Typography>
          </Stack>

          {error && <Alert severity="error" className={styles.alert}>Не удалось войти через Keycloak. Попробуйте ещё раз.</Alert>}

          <Stack className={styles.form}>
            <Typography variant="body2" color="text.secondary">
              Вход и регистрация выполняются на странице Keycloak.
            </Typography>
            <Button variant="contained" size="large" fullWidth startIcon={<LogIn size={18} />} onClick={login} className={styles.submitBtn}>
              Войти через Keycloak
            </Button>
          </Stack>
        </CardContent>
      </Card>
    </Box>
  )
}
