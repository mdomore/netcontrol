export interface ApiSession {
  apiBaseUrl: string
  token: string
}

export interface ApiRequestOptions {
  session: ApiSession
  method: 'GET' | 'POST' | 'PUT' | 'DELETE'
  path: string
  body?: unknown
}

export class ApiRequestError extends Error {
  status: number
  code: string
  details?: Record<string, unknown>
  method: string
  path: string

  constructor(params: {
    status: number
    code: string
    message: string
    details?: Record<string, unknown>
    method: string
    path: string
  }) {
    super(params.message)
    this.name = 'ApiRequestError'
    this.status = params.status
    this.code = params.code
    this.details = params.details
    this.method = params.method
    this.path = params.path
  }
}

interface APIErrorResponse {
  error?: {
    code?: string
    message?: string
    details?: Record<string, unknown>
  }
}

function normalizeBaseUrl(input: string): string {
  return input.trim().replace(/\/+$/, '')
}

export async function apiRequest<T>(options: ApiRequestOptions): Promise<T> {
  const url = `${normalizeBaseUrl(options.session.apiBaseUrl)}${options.path}`
  const headers: Record<string, string> = {
    Authorization: `Bearer ${options.session.token}`,
  }
  const init: RequestInit = {
    method: options.method,
    headers,
  }

  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    init.body = JSON.stringify(options.body)
  }

  const response = await fetch(url, init)
  const responseText = await response.text()
  const payload = tryParseJSON(responseText)

  if (!response.ok) {
    const apiError = payload as APIErrorResponse | null
    throw new ApiRequestError({
      status: response.status,
      code: apiError?.error?.code ?? 'API_REQUEST_FAILED',
      message:
        apiError?.error?.message ?? `request failed with status ${response.status}`,
      details: apiError?.error?.details,
      method: options.method,
      path: options.path,
    })
  }

  if (response.status === 204 || responseText.trim() === '') {
    return undefined as T
  }

  return (payload ?? undefined) as T
}

function tryParseJSON(input: string): unknown | null {
  if (input.trim() === '') {
    return null
  }
  try {
    return JSON.parse(input)
  } catch {
    return null
  }
}
