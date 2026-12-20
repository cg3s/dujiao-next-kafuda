import { api, userApi } from './client'
import { currentAdminToken } from '../utils/memberView'
import type { CreatePaymentPayload } from './types'
import { withOrderSource } from '../utils/orderSource'
import type { GuestOrderAuth } from '../utils/guestOrderAuth'

type GuestAuthInput = {
    email?: string
    order_password?: string
    [key: string]: any
}

function encodeGuestAuthorization(email: string, orderPassword: string): string {
    const bytes = new TextEncoder().encode(`${email.trim().toLowerCase()}\n${orderPassword.trim()}`)
    let binary = ''
    for (const byte of bytes) {
        binary += String.fromCharCode(byte)
    }
    const token = btoa(binary)
        .replace(/\+/g, '-')
        .replace(/\//g, '_')
        .replace(/=+$/g, '')
    return `Guest ${token}`
}

function splitGuestAuth(input: GuestAuthInput = {}) {
    const { email = '', order_password = '', ...payload } = input
    return {
        payload,
        headers: {
            Authorization: encodeGuestAuthorization(String(email), String(order_password)),
        },
    }
}

export function withGuestAuth(input: GuestAuthInput, options: Record<string, any> = {}) {
    const { payload, headers } = splitGuestAuth(input)
    return {
        payload,
        options: {
            ...options,
            headers: { ...(options.headers || {}), ...headers },
        },
    }
}

export const userOrderAPI = {
    preview: (data: any) => userApi.post('/orders/preview', data),
    getPaymentChannels: (data: any) => userApi.post('/order/payment-channels', data),
    create: (data: any) => userApi.post('/orders', withOrderSource(data)),
    createAndPay: (data: any, authToken: string, groupKey?: string) => userApi.post('/orders/create-and-pay', withOrderSource(data), {
        authToken,
        ...(groupKey ? { headers: { 'Idempotency-Key': groupKey }, silentBusinessError: true } : {}),
    }),
    list: (params?: any) => userApi.get('/orders', { params }),
    stats: (params?: any) => userApi.get('/orders/stats', { params }),
    sendGuestClaimCode: (orderNo: string, { email, order_password }: GuestOrderAuth, authToken: string) =>
        userApi.post(`/orders/${encodeURIComponent(orderNo)}/claim-guest/code`, { email, order_password },
            { authToken, sensitiveBody: true, silentBusinessError: true }),
    claimGuest: (orderNo: string, { email, order_password }: GuestOrderAuth, authToken: string, code?: string) =>
        userApi.post(`/orders/${encodeURIComponent(orderNo)}/claim-guest`, { email, order_password, code },
            { authToken, sensitiveBody: true, silentBusinessError: true }),
    detail: (orderNo: string, options?: any) => userApi.get(`/orders/${encodeURIComponent(orderNo)}`, options),
    directStatus: (orderNo: string) => userApi.get(`/orders/${encodeURIComponent(orderNo)}/direct-status`, { silentBusinessError: true }),
    authorizeDirect: (orderNo: string, session: string) => userApi.post(`/orders/${encodeURIComponent(orderNo)}/direct-authorize`, { session }, { sensitiveBody: true, silentBusinessError: true }),
    hostedRechargeStatus: (orderNo: string) => userApi.get(`/orders/${encodeURIComponent(orderNo)}/hosted-recharge/status`, { silentBusinessError: true }),
    submitHostedRecharge: (orderNo: string, payload: { credential_mode?: string; session?: string; access_token?: string; customer_confirmed_email: boolean }) =>
        userApi.post(`/orders/${encodeURIComponent(orderNo)}/hosted-recharge/submit`, payload, { sensitiveBody: true, silentBusinessError: true }),
    cancel: (orderNo: string) => userApi.post(`/orders/${encodeURIComponent(orderNo)}/cancel`),
    downloadFulfillment: (orderNo: string) => userApi.get(`/orders/${encodeURIComponent(orderNo)}/fulfillment/download`, { blob: true }),
    downloadInvoice: (orderNo: string) => userApi.get(`/orders/${encodeURIComponent(orderNo)}/invoice-file`, { blob: true }),
    searchInvoiceTitles: (q: string) => userApi.get('/orders/invoice-titles', { params: { q }, silentBusinessError: true }),
}

export const guestOrderAPI = {
    preview: (data: any) => userApi.post('/guest/orders/preview', data),
    create: (data: any) => userApi.post('/guest/orders', withOrderSource(data)),
    createAndPay: (data: any) => userApi.post('/guest/orders/create-and-pay', withOrderSource(data)),
    list: (params: GuestAuthInput) => {
        const request = withGuestAuth(params)
        return userApi.get('/guest/orders', { ...request.options, params: request.payload })
    },
    detail: (orderNo: string, params: GuestAuthInput, options?: any) => {
        const request = withGuestAuth(params, options)
        return userApi.get(`/guest/orders/${encodeURIComponent(orderNo)}`, { ...request.options, params: request.payload })
    },
    directStatus: (orderNo: string, params: GuestAuthInput) => {
        const request = withGuestAuth(params, { silentBusinessError: true })
        return userApi.get(`/guest/orders/${encodeURIComponent(orderNo)}/direct-status`, { ...request.options, params: request.payload })
    },
    authorizeDirect: (orderNo: string, session: string, params: GuestAuthInput) => {
        const request = withGuestAuth(params, { sensitiveBody: true, silentBusinessError: true })
        return userApi.post(`/guest/orders/${encodeURIComponent(orderNo)}/direct-authorize`, { session }, request.options)
    },
    hostedRechargeStatus: (orderNo: string, params: GuestAuthInput) => {
        const request = withGuestAuth(params, { silentBusinessError: true })
        return userApi.get(`/guest/orders/${encodeURIComponent(orderNo)}/hosted-recharge/status`, { ...request.options, params: request.payload })
    },
    submitHostedRecharge: (
        orderNo: string,
        payload: { credential_mode?: string; session?: string; access_token?: string; customer_confirmed_email: boolean },
        params: GuestAuthInput,
    ) => {
        const request = withGuestAuth(params, { sensitiveBody: true, silentBusinessError: true })
        return userApi.post(`/guest/orders/${encodeURIComponent(orderNo)}/hosted-recharge/submit`, payload, request.options)
    },
    downloadFulfillment: (orderNo: string, params: GuestAuthInput) => {
        const request = withGuestAuth(params, { blob: true })
        return userApi.get(`/guest/orders/${encodeURIComponent(orderNo)}/fulfillment/download`, { ...request.options, params: request.payload })
    },
    downloadInvoice: (orderNo: string, params: GuestAuthInput) => {
        const request = withGuestAuth(params, { blob: true })
        return userApi.get(`/guest/orders/${encodeURIComponent(orderNo)}/invoice-file`, { ...request.options, params: request.payload })
    },
    searchInvoiceTitles: (q: string) => userApi.get('/guest/orders/invoice-titles', { params: { q }, silentBusinessError: true }),
    createPayment: (data: GuestAuthInput) => {
        const request = withGuestAuth(data)
        return userApi.post('/guest/payments', request.payload, request.options)
    },
    capturePayment: (id: number, data: GuestAuthInput) => {
        const request = withGuestAuth(data)
        return userApi.post(`/guest/payments/${id}/capture`, request.payload, request.options)
    },
    latestPayment: (params: GuestAuthInput) => {
        const request = withGuestAuth(params, { silentBusinessError: true })
        return userApi.get('/guest/payments/latest', { ...request.options, params: request.payload })
    },
}

export const paymentAPI = {
    create: (data: CreatePaymentPayload) => userApi.post('/payments', data),
    capture: (id: number) => userApi.post(`/payments/${id}/capture`),
    latest: (params: any) => userApi.get('/payments/latest', { params, silentBusinessError: true }),
}

function withAdminAuth(options: Record<string, any> = {}) {
    const token = currentAdminToken()?.trim()
    return {
        ...options,
        headers: {
            ...(options.headers || {}),
            ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
    }
}

export const hasAdminAssistToken = (): boolean => Boolean(currentAdminToken()?.trim())

export const adminAssistOrderAPI = {
    detail: (orderNo: string, options?: any) =>
        api.get(`/admin/order-delivery/${encodeURIComponent(orderNo)}`, withAdminAuth(options)),
    downloadInvoice: (orderId: number) =>
        api.get(`/admin/orders/${orderId}/invoice-file`, withAdminAuth({ blob: true })),
    directStatus: (orderNo: string) =>
        api.get(`/admin/order-delivery/${encodeURIComponent(orderNo)}/direct-status`, withAdminAuth({ silentBusinessError: true })),
    authorizeDirect: (orderNo: string, session: string) =>
        api.post(`/admin/order-delivery/${encodeURIComponent(orderNo)}/direct-authorize`, { session }, withAdminAuth({ sensitiveBody: true, silentBusinessError: true })),
    hostedRechargeStatus: (orderNo: string) =>
        api.get(`/admin/order-delivery/${encodeURIComponent(orderNo)}/hosted-recharge/status`, withAdminAuth({ silentBusinessError: true })),
    submitHostedRecharge: (
        orderNo: string,
        payload: { credential_mode?: string; session?: string; access_token?: string; customer_confirmed_email: boolean },
    ) =>
        api.post(`/admin/order-delivery/${encodeURIComponent(orderNo)}/hosted-recharge/submit`, payload, withAdminAuth({ sensitiveBody: true, silentBusinessError: true })),
    downloadFulfillment: (orderNo: string) =>
        api.get(`/admin/order-delivery/${encodeURIComponent(orderNo)}/fulfillment/download`, withAdminAuth({ blob: true })),
}
