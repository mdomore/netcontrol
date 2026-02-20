import { appConfig } from '../app/config'

export async function apiGet<T>(path: string, token: string): Promise<T> {
  const response = await fetch(`${appConfig.apiBaseUrl}${path}`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  })

  if (!response.ok) {
    throw new Error(`API request failed (${response.status})`)
  }

  return (await response.json()) as T
}
