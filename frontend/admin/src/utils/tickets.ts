import type { TicketHours, TicketServiceSettings } from '@/api/tickets'

export const ticketImageTypes = ['image/png', 'image/jpeg']
export const ticketImageLimit = 3

export function validateImages(files: File[], current: number) {
  if (current + files.length > ticketImageLimit) return 'tooMany'
  if (files.some(file => !ticketImageTypes.includes(file.type))) return 'imageType'
  if (files.some(file => !file.size || file.size > 5 * 1024 * 1024)) return 'imageSize'
  return ''
}

const sensitive = /(?:access[_-]?token|refresh[_-]?token|session[_-]?token|authorization|password|api[_-]?key|密码|密碼|验证码|驗證碼|口令|密钥|金鑰|cvv|cvc|otp|verification code)["'\s]*(?:[:=：是为為]|\s)\s*["']?\S+|bearer\s+\S+|eyJ[A-Za-z0-9_-]{15,}\.|sk-[A-Za-z0-9_-]{15,}|(?:\d[ -]?){15}\d|(?:验证码|驗證碼)\d{4,8}/i
export const unsafeTicketText = (text: string) => sensitive.test(text.replace(/\bDJ[0-9]{16,24}\b/gi, ''))

const ticketTime = /^([01]\d|2[0-3]):[0-5]\d$/
const integer = (value: number, max: number) => Number.isInteger(value) && value > 0 && value <= max

export function invalidTicketHours({ start, end, weekdays }: TicketHours) {
  return !weekdays.length || !ticketTime.test(start) || (!ticketTime.test(end) && end !== '24:00') || start >= end
}

export function serviceSettingsError(config: TicketServiceSettings) {
  const { hours, urgent_minutes, response_minutes, attachment_retention_days, quick_replies } = config
  if (!integer(attachment_retention_days, 365)) return 'retentionError'
  if (!integer(response_minutes, 10080) || !integer(urgent_minutes, response_minutes)) return 'minutesError'
  if (!hours?.timezone) return 'zoneError'
  try {
    new Intl.DateTimeFormat('en', { timeZone: hours.timezone })
  } catch {
    return 'zoneError'
  }
  if (invalidTicketHours(hours)) return 'scheduleError'
  for (const { title, body } of quick_replies) {
    if (!title.trim() || !body.trim() || title.length > 60 || body.length > 2000) return 'replyError'
    if (unsafeTicketText(title) || unsafeTicketText(body)) return 'sensitiveReply'
  }
  return ''
}
