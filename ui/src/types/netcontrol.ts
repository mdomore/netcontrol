export interface APIError {
  error: {
    code: string
    message: string
    details?: Record<string, unknown>
  }
  timestamp: string
  request_id: string
}

export interface PagelessListResponse<T> {
  items: T[]
}
