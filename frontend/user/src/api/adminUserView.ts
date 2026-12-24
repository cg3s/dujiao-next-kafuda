import { api, ApiRequestError } from './client'
import { currentAdminToken } from '../utils/memberView'

type Label = Record<string, string>
type Amount = string | number

export interface MemberView {
  id: number
  display_name: string
  email: string
  status: string
  member_level_id?: number
  wallet_balance: Amount
  total_recharged: Amount
  total_spent: Amount
  email_verified_at?: string
  totp_enabled_at?: string
  created_at: string
  last_login_at?: string
  enterprise?: { enterprise_name?: Label; work_email_masked?: string; status: string; expires_at?: string }
}

interface DatedItem { id: number; created_at: string; user_id?: number }

interface Sections {
  orders: DatedItem & {
    order_no: string; currency: string; status: string; total_amount: Amount
    group_buy_role?: 'leader' | 'member' | string
    items?: Array<{ title: Label; quantity: number; total_price: Amount }>
  }
  payments: DatedItem & {
    order_no?: string; recharge_no?: string; recharge_user_id?: number
    channel_name?: string; status: string; amount: Amount; currency: string
  }
  wallet: DatedItem & {
    type: string; direction: string; amount: string; currency: string; balance_after: string; remark: string
  }
  coupons: DatedItem & { coupon_code: string; discount_amount: Amount; order_id?: number }
  logins: DatedItem & { status: string; client_ip: string; login_source?: string }
}
export type Section = keyof Sections
export type MemberRecords = {
  [K in Section]: { section: K; rows: Sections[K][]; page: number; pages: number; total: number }
}[Section]

function adminSession() {
  return currentAdminToken()?.trim() || ''
}

// Pin every request to this tab's original admin. A member login in another
// tab must never be used as a fallback or cleared by an admin 401.
export function memberViewClient(rawID: string) {
  const id = Number(rawID)
  const token = adminSession()
  const current = () => !!token && adminSession() === token
  if (!/^[1-9]\d*$/.test(rawID) || !Number.isSafeInteger(id) || !current()) return null

  async function read(path: string, params: Record<string, number>) {
    if (!current()) throw new ApiRequestError('session', 'business', 401)
    const response = await api.get('/admin/' + path, {
      headers: { Authorization: 'Bearer ' + token },
      sensitiveBody: true,
      params,
      silentBusinessError: true,
    })
    if (!current()) throw new ApiRequestError('session', 'business', 401)
    return response.data
  }

  async function profile(): Promise<MemberView> {
    // The admin detail endpoint lazily creates missing wallets. The filtered
    // list uses the read-only balance query and includes the enterprise badge.
    const { data } = await read('users', { user_id: id, page: 1, page_size: 1 })
    if (!Array.isArray(data) || data.length !== 1 || data[0]?.id !== id) {
      throw new ApiRequestError('member', 'invalid-response', 404)
    }
    const { display_name, email, status, member_level_id, wallet_balance, total_recharged,
      total_spent, email_verified_at, totp_enabled_at, created_at, last_login_at, enterprise } = data[0]
    return { id, display_name, email, status, member_level_id, wallet_balance, total_recharged,
      total_spent, email_verified_at, totp_enabled_at, created_at, last_login_at, enterprise }
  }

  async function records(section: Section, page = 1): Promise<MemberRecords> {
    const paths = {
      orders: 'orders',
      payments: 'payments',
      wallet: 'users/' + id + '/wallet/transactions',
      coupons: 'users/' + id + '/coupon-usages',
      logins: 'user-login-logs',
    }
    const scoped = section === 'coupons' || section === 'wallet'
    const { data, pagination } = await read(paths[section], {
      page, page_size: 10, ...(!scoped && { user_id: id }),
    })
    const rows = data ?? []
    if (!Array.isArray(rows) || rows.some(row =>
      !row || (row.user_id != null && row.user_id !== id)
      || (['orders', 'wallet', 'logins'].includes(section) && row.user_id !== id)
      || (section === 'payments' && row.recharge_user_id && row.recharge_user_id !== id)
    )) throw new ApiRequestError('scope', 'invalid-response', 403)

    return { section, rows, page, pages: Math.max(1, pagination?.total_page ?? 1), total: pagination?.total ?? rows.length }
  }

  return { current, profile, records }
}
