import { api, userApi } from './client'
import type { AffiliateWalletTransferPayload, AffiliateWithdrawApplyPayload } from './types'

export const affiliateAPI = {
    rebateBar: (page: number, pageSize: number, route: string) => api.get('/public/affiliate/rebate-bar', {
        params: { page, page_size: pageSize, route },
        silentBusinessError: true,
    }),
    trackClick: (data: { affiliate_code: string; visitor_key?: string; landing_path?: string; referrer?: string }) =>
        api.post('/public/affiliate/click', data),
    open: () => userApi.post('/affiliate/open'),
    dashboard: () => userApi.get('/affiliate/dashboard'),
    productRates: (productId: number) => userApi.get(`/affiliate/products/${productId}/rates`),
    commissions: (params?: any) => userApi.get('/affiliate/commissions', { params }),
    withdraws: (params?: any) => userApi.get('/affiliate/withdraws', { params }),
    applyWithdraw: (data: AffiliateWithdrawApplyPayload) =>
        userApi.post('/affiliate/withdraws', data),
    transferToWallet: (data: AffiliateWalletTransferPayload) =>
        userApi.post('/affiliate/wallet-transfers', data, { silentBusinessError: true, sensitiveBody: true }),
}
