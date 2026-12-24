import { api, userApi } from './client'
import { getAffiliateCode, getAffiliateVisitorKey } from '../utils/affiliate'
import { groupKey, type Group, type Offer } from '../utils/groupBuy'
import { currentUserToken, isMemberView } from '../utils/memberView'

export interface Eligibility {
  eligible: boolean
  reason?: string
  offer?: Offer
  expires_at?: string
  group?: Group
}

export interface GroupList { items: Group[]; total: number; enabled?: boolean; mine_menu_visible?: boolean }
export type GroupEvent = { order_no: string; campaign_id: number; action: 'exposed' }
  | { group_id: string; action: 'copy' | 'poster' }
export interface Preferences { telegram: boolean; reminder: boolean }
export interface Offers { enabled: boolean; public_enabled: boolean; items: Offer[] }
export interface Selection { token?: string; id?: string }
const path = '/group-buys'
const options = { silentBusinessError: true, sensitiveBody: true }
const write = (key = groupKey()) => ({ ...options, headers: { 'Idempotency-Key': key } })
const data = async <T>(request: Promise<{ data: any }>): Promise<T> => (await request).data.data

export const groupBuyAPI = {
  async event(event: GroupEvent, token: string) {
    if (isMemberView() || !token || token !== currentUserToken()) return
    // A background metric must not redirect an expired session during another action.
    const request = write()
    await api.post(path + '/events', event, {
      ...request,
      headers: { ...request.headers, Authorization: 'Bearer ' + token },
    })
  },
  offers: (product_id?: number, sku_id?: number) =>
    data<Offers>(api.get('/public/group-buys/offers', { ...options, params: { product_id, sku_id } })),
  find: (params: { campaign_id?: number; product_id?: number; sku_id?: number; page: number; page_size: number }) =>
    data<GroupList>(api.get('/public/group-buys/groups', { ...options, params })),
  resolve: (selection: Selection, select = false) =>
    data<Group>(api.post('/public/group-buys/resolve', { ...selection, select }, write())),
  accept: (id: string, selection: Selection = {}, ruleVersion?: number) =>
    data<{ intent: string; offer: Offer; affiliate_code?: string }>(userApi.post(path + '/accept', {
      id, token: selection.token, public: selection.id === id, rule_version: ruleVersion,
      visitor_key: getAffiliateVisitorKey(), affiliate_code: getAffiliateCode(),
    }, write())),
  eligibility: (order_no: string) =>
    data<Eligibility>(userApi.get(path + '/eligibility', { ...options, params: { order_no } })),
  create: (order_no: string, offer: Offer, key: string) =>
    data<Group>(userApi.post(path, { order_no, campaign_id: offer.campaign_id, rule_version: offer.rule_version }, write(key))),
  get: (id: string) => data<Group>(userApi.get(path + '/' + encodeURIComponent(id), options)),
  list: (params: { role?: string; status?: string; page: number; page_size: number }) =>
    data<GroupList>(userApi.get(path, { ...options, params })),
  visibility: (id: string, visible: boolean) =>
    userApi.post(path + '/' + encodeURIComponent(id) + '/visibility', { public: visible }, write()),
  preferences: () => data<Preferences>(userApi.get(path + '/preferences', options)),
  savePreferences: (prefs: Preferences) => userApi.put(path + '/preferences', prefs, write()),
}
