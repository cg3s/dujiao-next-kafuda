import { api, userApi } from './client'

export const productAPI = {
    list: (params?: any) => api.get('/public/products', { params }),
    detail: (slug: string) => api.get(`/public/products/${slug}`),
}

export const postAPI = {
    list: (params?: any) => api.get('/public/posts', { params }),
    categories: () => api.get('/public/post-categories'),
    detail: (slug: string) => api.get(`/public/posts/${encodeURIComponent(slug)}`),
}

export const bannerAPI = {
    list: (params?: any) => api.get('/public/banners', { params }),
}

export const categoryAPI = {
    list: (params?: any) => api.get('/public/categories', { params }),
}

export const memberLevelAPI = {
    list: () => api.get('/public/member-levels'),
}

export const tutorialAPI = {
    detail: (slug: string) => api.get(`/public/tutorials/${encodeURIComponent(slug)}`),
}

export const smsVerifyAPI = {
    listServices: () => api.get('/public/sms/services'),
    listCountries: (serviceCode: string) => api.get(`/public/sms/services/${encodeURIComponent(serviceCode)}/countries`),
    previewOrder: (payload: { service_code: string; country_code: string; coupon_code?: string }) =>
        userApi.post('/sms/orders/preview', payload),
    createOrder: (payload: { service_code: string; country_code: string; coupon_code?: string }) =>
        userApi.post('/sms/orders', payload),
    listOrders: (params?: { page?: number; page_size?: number }) => userApi.get('/sms/orders', { params }),
    getOrder: (orderNo: string) => userApi.get(`/sms/orders/${encodeURIComponent(orderNo)}`),
    cancelOrder: (orderNo: string) => userApi.post(`/sms/orders/${encodeURIComponent(orderNo)}/cancel`, {}),
}
