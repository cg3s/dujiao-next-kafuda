export interface SiteContact {
  telegram?: string
  whatsapp?: string
  email?: string
  support_url?: string
  wechat?: string
  wechat_group_qr?: string
}

function groupQrPath(value: unknown): string {
  const path = typeof value === 'string' ? value.trim() : ''
  if (!path || /[\s\\\p{Cc}]/u.test(path)) return ''
  try {
    if (path.startsWith('/uploads/')) {
      const pathname = decodeURIComponent(path.replace(/[?#].*$/, ''))
      if (pathname.includes('\\') || pathname.split('/').slice(2).some(part => !part || part === '.' || part === '..')) return ''
      return path
    }
    if (!/^https?:\/\/[^/]/i.test(path)) return ''
    const url = new URL(path)
    return url.hostname && !url.username && !url.password ? url.href : ''
  } catch {
    return ''
  }
}

export function resolveWeChatContact(contact?: SiteContact | null) {
  const value = typeof contact?.wechat === 'string' ? contact.wechat.trim() : ''
  const id = /[\s\p{Cc}]/u.test(value) || Array.from(value).length > 64 ? '' : value
  const qr = groupQrPath(contact?.wechat_group_qr)
  return id || qr ? { id, qr } : null
}

export function hasContactChannels(contact?: SiteContact | null): boolean {
  return Boolean(contact?.telegram || contact?.whatsapp || contact?.email || contact?.support_url || resolveWeChatContact(contact))
}
