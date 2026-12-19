import { groupBuys, type Group } from '@/api/groupBuys'

type Member = Group['members'][number]
export function difference(member: Member) {
  const fen = (value?: string | null) => {
    if (!value || !/^-?\d+(\.\d{1,2})?$/.test(value)) return NaN
    const [whole, fraction = ''] = value.split('.')
    const amount = Number(whole + fraction.padEnd(2, '0'))
    return Number.isSafeInteger(amount) ? amount : NaN
  }
  const delta = fen(member.upstream_margin) - fen(member.settled)
  return Number.isSafeInteger(delta) ? (delta / 100).toFixed(2) : undefined
}

// Quote every field, neutralize formula prefixes, and preserve unknown payouts
// as empty cells. Group-wide totals appear only once when there are many members.
export function csvRow(values: unknown[]) {
  return values.map(value => {
    const raw = String(value ?? '').replace(/[\0\r\n\t]/g, ' ')
    const text = /^\s*[=+@\-＝＋＠－]/.test(raw) && !/^-\d+(\.\d{1,2})?$/.test(raw) ? "'" + raw : raw
    return '"' + text.replace(/"/g, '""') + '"'
  }).join(',') + '\r\n'
}

export async function exportGroups(filters: Record<string, unknown>, total: number, label: (key: string) => string) {
  const columns = ['groupID','campaignID','name','mode','stage','issue','created_at','expires_at','confirm_at','reserved','spent',
    'role','memberID','order','memberStatus','delivered','amount','wallet','online','margin','reward','commission',
    'commission_amount','walletRef','paymentID','upstream_supply','upstream_margin','upstream_paid_at','settled','difference']
  const lines = ['\uFEFF', csvRow(columns.map(label))]
  const ids = new Set<string>()
  for (let page = 1; ids.size < total; page++) {
    const data = await groupBuys.list<Group>('export', { ...filters, page, page_size: 100 })
    if (data.total !== total || !data.items.length) return false
    for (const row of data.items) {
      if (ids.has(row.id)) return false
      ids.add(row.id)
      for (const [index, m] of (row.members?.length ? row.members : [undefined]).entries()) {
        lines.push(csvRow([
          row.id, row.campaign_id, row.name, row.mode, row.status, row.reason, row.created_at, row.expires_at,
          row.confirm_at, index ? null : row.reserved, index ? null : row.spent, m?.role, m?.user_id, m?.order_no,
          m?.status, m?.delivered_at, m?.amount, m?.wallet, m?.online, m?.margin, m?.reward, m?.commission,
          m?.commission_amount, m?.wallet_ref, m?.payment_id, m?.upstream_supply, m?.upstream_margin,
          m?.upstream_paid_at, m?.settled, m && difference(m),
        ]))
      }
    }
  }
  if (ids.size !== total || !total) return false
  const blob = new Blob(lines, { type: 'text/csv;charset=utf-8;' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = 'group-buy-reconciliation-' + new Date().toISOString().slice(0, 10) + '.csv'
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  return true
}
