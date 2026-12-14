import { useMutation, useQuery } from '@tanstack/react-query'
import { api, ApiError } from './client'

/** What the consent page shows about an agent asking for access. */
export interface AuthorizeInfo {
  clientName: string
  redirectHost: string
  signedIn: boolean
  allowed: boolean
  /** Why the signed-in user may not allow it. */
  reason?: 'not_admin' | 'mcp_off'
  /** The permissions the agent asks for; read is always among them. */
  scopes?: McpScope[]
  /** Scopes the agent did not ask for that the admin may tick too (unticked at first). */
  offered?: McpScope[]
}

/** What one connected agent may do through MCP. */
export type McpScope = 'read' | 'data' | 'pages' | 'stock' | 'settings' | 'modules' | 'roles' | 'personal'


export interface AuthorizeRequest {
  clientId: string
  redirectUri: string
  codeChallenge: string
  codeChallengeMethod: string
  state: string
  resource: string
  /** The OAuth scope string the agent sent. */
  scope: string
  /** The permissions the admin left ticked. */
  scopes: McpScope[]
  approve: boolean
}

export function useAuthorizeInfo(clientId: string, redirectUri: string, scope: string, signedIn: boolean) {
  return useQuery<AuthorizeInfo, ApiError>({
    queryKey: ['oauth', 'info', clientId, redirectUri, scope, signedIn],
    queryFn: () =>
      api<AuthorizeInfo>(
        `/oauth/authorize-info?${new URLSearchParams({ client_id: clientId, redirect_uri: redirectUri, scope })}`,
      ),
    enabled: clientId !== '' && redirectUri !== '',
    retry: false,
  })
}

export function useAuthorize() {
  return useMutation<{ redirect: string }, ApiError, AuthorizeRequest>({
    mutationFn: (body) => api<{ redirect: string }>('/oauth/authorize', { method: 'POST', body: JSON.stringify(body) }),
  })
}
