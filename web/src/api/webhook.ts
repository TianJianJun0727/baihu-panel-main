import { request } from './index'

export interface WebhookSettings {
  enabled: boolean
  credential_version: number
  max_body_bytes: number
  idempotency_mode: 'optional' | 'required'
  header_allowlist: string[]
  query_allowlist: string[]
}
export interface WebhookConfig extends WebhookSettings {
  endpoint_id: string
  url: string
  url_once?: string
}
export interface WebhookDelivery {
  id: string
  task_id: string
  status: string
  received_at: number
  finished_at: number
  log_id?: string
  replay_of?: string
  error_code?: string
  body_bytes: number
  payload_available: boolean
}
const id = encodeURIComponent
export const webhookAPI = {
  get: (taskId: string) => request<WebhookConfig>(`/tasks/${id(taskId)}/webhook`),
  update: (taskId: string, config: WebhookSettings) => request<WebhookConfig>(`/tasks/${id(taskId)}/webhook`, { method: 'PUT', body: JSON.stringify(config) }),
  rotate: (taskId: string, config: WebhookSettings) => request<WebhookConfig>(`/tasks/${id(taskId)}/webhook/rotate`, { method: 'POST', body: JSON.stringify(config) }),
  list: (taskId: string, offset = 0) => request<WebhookDelivery[]>(`/tasks/${id(taskId)}/webhook/deliveries?offset=${offset}`),
  detail: (deliveryId: string) => request<{ delivery: WebhookDelivery; body: string }>(`/webhook-deliveries/${id(deliveryId)}?include_body=true`),
  replay: (deliveryId: string) => request<WebhookDelivery>(`/webhook-deliveries/${id(deliveryId)}/replay`, { method: 'POST' }),
}
export const defaultWebhookSettings = (): WebhookSettings => ({
  enabled: true, credential_version: 0, max_body_bytes: 262144,
  idempotency_mode: 'optional', header_allowlist: [], query_allowlist: [],
})
