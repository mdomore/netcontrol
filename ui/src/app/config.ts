const defaultApiBaseUrl = 'http://127.0.0.1:8080'
const defaultOrgID = '00000000-0000-0000-0000-000000000001'

export const appConfig = {
  apiBaseUrl:
    (import.meta.env.VITE_NETCONTROL_API_BASE_URL as string | undefined) ??
    defaultApiBaseUrl,
  organizationId:
    (import.meta.env.VITE_NETCONTROL_ORG_ID as string | undefined) ?? defaultOrgID,
}
