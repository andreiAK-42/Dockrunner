import { KEYCLOAK_URL } from '../config/appConfig'

const REALM = 'dockrunner'
const CLIENT_ID = 'dockrunner-panel'
const ID_TOKEN_KEY = 'dockrunner_id_token'
const VERIFIER_KEY = 'dockrunner_pkce_verifier'

const base = `${KEYCLOAK_URL}/realms/${REALM}/protocol/openid-connect`

export const redirectUri = () => `${window.location.origin}/auth/callback`

function randomString(len: number) {
  const chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~'
  const arr = crypto.getRandomValues(new Uint8Array(len))
  return Array.from(arr, (b) => chars[b % chars.length]).join('')
}

async function challenge(verifier: string) {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier))
  return btoa(String.fromCharCode(...new Uint8Array(digest)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
}

// startLogin уводит браузер на форму Keycloak (authorization code + PKCE).
export async function startLogin() {
  const verifier = randomString(64)
  sessionStorage.setItem(VERIFIER_KEY, verifier)
  const params = new URLSearchParams({
    client_id: CLIENT_ID,
    redirect_uri: redirectUri(),
    response_type: 'code',
    scope: 'openid profile',
    code_challenge: await challenge(verifier),
    code_challenge_method: 'S256',
  })
  window.location.href = `${base}/auth?${params}`
}

export interface TokenResponse {
  access_token: string
  refresh_token: string
  expires_in: number
  id_token?: string
}

async function tokenRequest(body: URLSearchParams): Promise<TokenResponse> {
  const res = await fetch(`${base}/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body,
  })
  if (!res.ok) {
    throw new Error('Keycloak отклонил запрос токена')
  }
  return res.json() as Promise<TokenResponse>
}

function rememberIdToken(tok: TokenResponse) {
  if (tok.id_token) {
    localStorage.setItem(ID_TOKEN_KEY, tok.id_token)
  }
}

// completeLogin меняет code из callback на пару токенов.
export async function completeLogin(code: string): Promise<TokenResponse> {
  const verifier = sessionStorage.getItem(VERIFIER_KEY) || ''
  sessionStorage.removeItem(VERIFIER_KEY)
  const tok = await tokenRequest(new URLSearchParams({
    grant_type: 'authorization_code',
    client_id: CLIENT_ID,
    code,
    redirect_uri: redirectUri(),
    code_verifier: verifier,
  }))
  rememberIdToken(tok)
  return tok
}

export async function refreshTokens(refreshToken: string): Promise<TokenResponse> {
  const tok = await tokenRequest(new URLSearchParams({
    grant_type: 'refresh_token',
    client_id: CLIENT_ID,
    refresh_token: refreshToken,
  }))
  rememberIdToken(tok)
  return tok
}

// logoutRedirect гасит сессию в Keycloak и возвращает на /login.
export function logoutRedirect() {
  const idToken = localStorage.getItem(ID_TOKEN_KEY)
  localStorage.removeItem(ID_TOKEN_KEY)
  const params = new URLSearchParams({
    client_id: CLIENT_ID,
    post_logout_redirect_uri: `${window.location.origin}/login`,
  })
  if (idToken) {
    params.set('id_token_hint', idToken)
  }
  window.location.href = `${base}/logout?${params}`
}
