import { api } from './client'
import type {
  AdminCategory,
  AdminProduct,
  AdminFulfillment,
  AdminCardSecret,
  AdminCoupon,
  AdminMemberLevel,
  AdminMemberLevelPrice,
  AdminPromotion,
  AdminWholesalePrice,
  AdminBanner,
  AdminPost,
  PostTagInput,
  PostTaxonomyUpdate,
  AdminPaymentChannel,
  AdminUser,
  AdminSiteConnection,
  AdminResellerProfileApprovePayload,
  AdminResellerProfileUpdatePayload,
  AdminResellerProductSettingUpdatePayload,
  AdminResellerReasonPayload,
  AdminResellerSiteConfigPayload,
  AdminResellerSystemDomainPayload,
} from './types'

export interface CaptchaPayload {
  captcha_id?: string
  captcha_code?: string
  turnstile_token?: string
}

export interface AdminLoginRequest {
  username: string
  password: string
  captcha_payload?: CaptchaPayload
}

export interface AdminLoginPasswordResponse {
  requires_totp: false
  token: string
  user: {
    id: number
    username: string
  }
  expires_at: string
}

export interface AdminLoginChallengeResponse {
  requires_totp: true
  challenge_token: string
  challenge_expires_at: string
}

export type AdminLoginResponse = AdminLoginPasswordResponse | AdminLoginChallengeResponse

export interface TwoFAStatus {
  enabled: boolean
  enabled_at?: string
  recovery_codes_remaining: number
  recovery_codes_total: number
}

export interface SetupTwoFAResponse {
  secret: string
  otpauth_url: string
  expires_at: string
}

export interface EnableTwoFAResponse {
  enabled_at: string
  recovery_codes: string[]
}

export interface Verify2FAPayload {
  challenge_token: string
  code?: string
  recovery_code?: string
}

export interface AdminAuthzPolicy {
  subject: string
  object: string
  action: string
}

export interface AdminAuthzRole {
  role: string
  immutable: boolean
}

export interface AdminAuthzMeResponse {
  admin_id: number
  is_super: boolean
  roles: string[]
  policies: AdminAuthzPolicy[]
}

export interface AdminAuthzAdmin {
  id: number
  username: string
  is_super: boolean
  last_login_at?: string
  created_at?: string
  roles?: string[]
  totp_enabled?: boolean
  totp_enabled_at?: string
}

export interface AuthzCreateAdminRequest {
  username: string
  password: string
  is_super?: boolean
}

export interface AdminAPIToken {
  id: number
  admin_id: number
  name: string
  ip_whitelist: string[]
  expires_at: string
  last_used_at: string | null
  revoked_at: string | null
  created_at: string
  status: 'active' | 'expired' | 'revoked' | 'invalidated'
}

export interface CreateAdminAPITokenRequest {
  name: string
  expires_at: string
  ip_whitelist: string[]
}

export interface AuthzUpdateAdminRequest {
  username?: string
  password?: string
  is_super?: boolean
}

export interface AdminAuthzAuditLog {
  id: number
  operator_admin_id: number
  operator_username: string
  target_admin_id?: number
  target_username: string
  action: string
  role: string
  object: string
  method: string
  request_id: string
  detail: Record<string, unknown>
  created_at: string
}

export interface AdminPermissionCatalogItem {
  module: string
  method: string
  object: string
  permission: string
}

export interface AdminWalletAccount {
  id: number
  user_id: number
  balance: string
  created_at: string
  updated_at: string
}

export interface AdminWalletTransaction {
  id: number
  user_id: number
  order_id?: number | null
  type: string
  direction: string
  amount: string
  balance_before: string
  balance_after: string
  currency: string
  reference: string
  remark: string
  created_at: string
  updated_at: string
}

export interface AdminWalletRechargeUser {
  id: number
  email: string
  display_name: string
}

export interface AdminWalletRecharge {
  id: number
  recharge_no: string
  client_ip?: string
  refunded_amount?: string
  user_id: number
  payment_id: number
  channel_id: number
  provider_type: string
  channel_type: string
  interaction_mode: string
  amount: string
  payable_amount: string
  fee_rate: string
  fee_amount: string
  currency: string
  status: string
  remark?: string
  paid_at?: string
  created_at: string
  updated_at: string
  channel_name?: string
  payment_status?: string
  user?: AdminWalletRechargeUser
}

export interface AdminAdjustWalletPayload {
  amount: string
  operation?: 'add' | 'subtract'
  currency?: string
  remark: string
}

export interface AdminRefundToWalletPayload {
  amount: string
  remark?: string
}

export interface AdminManualRefundPayload {
  amount: string
  remark?: string
  payment_fee_refunded?: boolean
}

export interface AdminManualConfirmPaymentPayload {
  payment_id: number
  provider_ref?: string
  remark?: string
}

export interface AdminUpdateRefundPaymentFeePayload {
  payment_fee_refunded: boolean
}

export interface AdminBatchCardSecretStatusPayload {
  ids?: number[]
  batch_id?: number
  filter?: AdminCardSecretQueryPayload
  status: 'available' | 'reserved' | 'used'
}

export interface AdminBatchCardSecretDeletePayload {
  ids?: number[]
  batch_id?: number
  filter?: AdminCardSecretQueryPayload
}

export interface AdminExportCardSecretsPayload {
  ids?: number[]
  batch_id?: number
  filter?: AdminCardSecretQueryPayload
  format: 'txt' | 'csv'
}

export interface AdminExportAvailableCardSecretsPayload {
  product_id: number
  sku_id?: number
  batch_id?: number
  limit: number
  format: 'txt' | 'csv'
  delete_after_export?: boolean
}

export interface AdminCardSecretQueryPayload {
  product_id?: number
  sku_id?: number
  batch_id?: number
  status?: string
  secret?: string
  batch_no?: string
}

export type AdminGiftCardStatus = 'active' | 'redeemed' | 'disabled'

export interface AdminGenerateGiftCardsPayload {
  name: string
  quantity: number
  amount: string
  expires_at?: string
}

export interface AdminUpdateGiftCardPayload {
  name?: string
  status?: Exclude<AdminGiftCardStatus, 'redeemed'>
  expires_at?: string
}

export interface AdminBatchGiftCardStatusPayload {
  ids: number[]
  status: 'active' | 'disabled'
}

export interface AdminExportGiftCardsPayload {
  ids: number[]
  format: 'txt' | 'csv'
}

export interface AdminGenerateInviteCodesPayload {
  quantity: number
  code?: string
  max_uses: number
  expires_at?: string
  note?: string
}

export interface AdminUpdateInviteCodePayload {
  max_uses?: number
  expires_at?: string
  status?: 'active' | 'disabled'
  note?: string
}

export interface AdminAffiliateSetting {
  enabled: boolean
  commission_rate: number
  confirm_days: number
  min_withdraw_amount: number
  withdraw_channels: string[]
  wallet_transfer_enabled: boolean
  min_wallet_transfer_amount: number
  wallet_transfer_bonus_percent: number
}

export interface AffiliateRebateCopy {
  title: string
  earned: string
  anonymous: string
  invite: string
  share: string
  how: string
  guide: string
  description: string
  go: string
}

export interface AffiliateRebateSpotlight {
  mode: 'stage' | 'side' | 'inline' | 'activity'
  rotate: boolean
  interval_ms: number
  page_size: number
  invite_enabled: boolean
  invite_image: string
  invite_path: string
  copy: Record<'zh-CN' | 'zh-TW' | 'en-US', AffiliateRebateCopy>
}

export interface AffiliateRebateBarSetting extends AffiliateRebateDisplay {
  pages?: {
    home_enabled: boolean
    routes: Record<string, AffiliateRebateDisplay>
  }
}

export interface AffiliateRebateDisplay {
  enabled: boolean
  position: 'above' | 'middle' | 'below'
  style: 'strip' | 'cards' | 'list'
  effect: 'up' | 'left' | 'fade' | 'none'
  interval_ms: number
  color: 'green' | 'blue' | 'purple' | 'gold'
  radius: number
  show_avatar: boolean
  show_time: boolean
  show_more: boolean
  max_items: number
  spotlight: AffiliateRebateSpotlight
}

export interface ComplianceStatus {
  acknowledged: boolean
  acknowledged_at?: string
  acknowledged_by_admin_id?: number
  acknowledged_by_username?: string
  version?: string
}

export interface ComplianceAcknowledgePayload {
  segment1: string
  segment2: string
  segment3: string
}

export interface KafudaCardProduct {
  product_code: string
  name: string
  restricted: boolean
  gpt_recommended: boolean
  open_fee_cents?: number
  min_amount_cents: number
}

export interface CatalogCostBreakdown {
  base_cny: string
  service_fee_cny?: string
  open_fee_cny?: string
  open_fee_shares?: number
  funding_fee_cny?: string
  funding_amount_usd?: string
  funding_fee_rate_bps?: number
  payment_fee_cny?: string
  payment_fee_rate_bps?: number
  fx_currency: string
  fx_amount: string
  fx_rate: number
  fx_source?: string
  fx_updated_at?: string
}

export interface KafudaCatalogOption {
  sku_code: string
  plan: string
  country: string
  label: string
  available: boolean
  catalog_revision: number
  currency?: string
  estimated_local_minor?: number | null
  local_exponent?: number | null
  estimated_cost_cny?: number | null
  cost_breakdown?: CatalogCostBreakdown | null
}

export interface KafudaCatalogData {
  options: KafudaCatalogOption[]
  stale: boolean
  enabled?: boolean
  synced_at?: string
  fx_unavailable?: boolean
  fees_incomplete?: boolean
}

export interface CatalogFeeConfig {
  service_fee_cents?: number | null
  open_fee_cents?: number | null
  funding_fee_rate_bps?: number | null
  payment_fee_rate_bps?: number
}

export interface CatalogFeePatch {
  service_fee_cents?: number
  open_fee_cents?: number
  funding_fee_rate_bps?: number
  payment_fee_rate_bps?: number
  clear_service_fee?: boolean
  clear_open_fee?: boolean
  clear_funding_fee_rate?: boolean
}

export interface KafudaConfigData extends CatalogFeeConfig {
  api_base_url: string
  has_api_key: boolean
  product_code: string
  open_fee_shares?: number
  max_cost_cents: number
  allowed_kinds: string[]
  sales_enabled: boolean
  reference_lookup_verified: boolean
  catalog_ttl_seconds: number
  catalog_refresh_interval_seconds: number
  poll_review_after_seconds: number
  poll_interval_seconds: number
  config_source: 'database' | 'config_file' | 'error' | string
  version: number
  updated_at?: string
  configured: boolean
  gateway_config_invalid: boolean
  worker_ready: boolean
  sales_block_reason: string
  catalog_enabled: boolean
  catalog_stale: boolean
  catalog_synced_at?: string
  catalog_expires_at?: string
  catalog_options_count: number
  cards: KafudaCardProduct[]
}

export interface KafudaConfigUpdatePayload extends CatalogFeePatch {
  api_base_url?: string
  api_key?: string
  clear_api_key?: boolean
  product_code?: string
  open_fee_shares?: number
  max_cost_cents?: number
  allowed_kinds?: string[]
  sales_enabled?: boolean
  reference_lookup_verified?: boolean
  catalog_ttl_seconds?: number
  catalog_refresh_interval_seconds?: number
  poll_review_after_seconds?: number
  poll_interval_seconds?: number
}

export interface QuefaConfigData {
  api_base_url: string
  partner_id: string
  key_id: string
  client_secret_configured: boolean
  webhook_secret_configured: boolean
  collection_mode: 'platform_collect' | 'agent_collect'
  sales_enabled: boolean
  allowed_pay_domains: string[]
  catalog_ttl_seconds: number
  catalog_refresh_interval_seconds: number
  poll_interval_seconds: number
  poll_review_after_seconds: number
  webhook_max_skew_seconds: number
  source: string
  version: number
  updated_at: string
}

export interface QuefaConfigUpdatePayload {
  api_base_url?: string
  partner_id?: string
  key_id?: string
  client_secret?: string
  clear_client_secret?: boolean
  webhook_secret?: string
  clear_webhook_secret?: boolean
  collection_mode?: 'platform_collect' | 'agent_collect'
  sales_enabled?: boolean
  allowed_pay_domains?: string[]
  catalog_ttl_seconds?: number
  catalog_refresh_interval_seconds?: number
  poll_interval_seconds?: number
  poll_review_after_seconds?: number
  webhook_max_skew_seconds?: number
}

export interface QuefaCatalogProduct {
  product_code: string
  title: string
  supply_price: string
  min_sale_price: string
  quote_required?: boolean
  currency: string
  fulfillment_mode?: string
  payment_country?: string
  payment_currency?: string
  max_quantity?: number
  collection_modes?: string[]
  delivery_modes?: string[]
  available: boolean
}

export interface QuefaOrderStatus {
  order_id: number
  parent_order_id: number
  product_code: string
  collection_mode: string
  delivery_mode: string
  cost_floor_amount: string
  sale_amount: string
  settlement_currency: string
  merchant_order_no: string
  upstream_order_id?: string
  latest_redemption_id?: string
  attempt_no: number
  progress_version: number
  progress_stage?: string
  progress_message?: string
  progress_updated_at?: string
  account_email_masked?: string
  paused?: boolean
  error_category?: string
  failure_code?: string
  stage: string
  upstream_status?: string
  result_code?: string
  retry_allowed: boolean
  next_action?: string
  recovery_action?: string
  refund_ref?: string
  procurement_refund_ref?: string
  price_adjustment_amount?: string
  price_adjustment_synced_at?: string
  upstream_refund_type?: string
  upstream_refund_amount?: string
  charge_amount_minor?: number
  charge_currency?: string
  card_last_four?: string
  exception_code?: string
  review_remark?: string
  poll_stopped: boolean
  next_poll_at?: string
  updated_at: string
  completed_at?: string
}

export interface AvanfinityDirectCardProduct {
  product_code: string
  name: string
  open_fee: string
  open_quote_version?: string
  recharge_rate: string
  min_amount: string
  max_amount: string
  can_open: boolean
  openai_blocked: boolean
  openai_disabled: boolean
  google_chatgpt_blocked: boolean
  restricted: boolean
}

export interface AvanfinityDirectConfigData extends CatalogFeeConfig {
  api_base_url: string
  has_credentials: boolean
  app_id_suffix: string
  key_ready: boolean
  product_code: string
  open_fee_shares?: number
  max_cost_cents: number
  sales_enabled: boolean
  catalog_ttl_seconds: number
  catalog_refresh_interval_seconds: number
  poll_interval_seconds: number
  poll_review_after_seconds: number
  config_source: string
  version: number
  updated_at?: string
  configured: boolean
  gateway_config_invalid: boolean
  worker_ready: boolean
  sales_block_reason: string
  catalog_stale: boolean
  catalog_enabled: boolean
  catalog_synced_at?: string
  catalog_expires_at?: string
  catalog_options_count: number
  cards: AvanfinityDirectCardProduct[]
}

export interface AvanfinityDirectConfigUpdatePayload extends CatalogFeePatch {
  api_base_url?: string
  app_id?: string
  app_secret?: string
  clear_credentials?: boolean
  product_code?: string
  open_fee_shares?: number
  max_cost_cents?: number
  sales_enabled?: boolean
  catalog_ttl_seconds?: number
  catalog_refresh_interval_seconds?: number
  poll_interval_seconds?: number
  poll_review_after_seconds?: number
}

export interface AvanfinityDirectCatalogData {
  options: KafudaCatalogOption[]
  cards: AvanfinityDirectCardProduct[]
  enabled?: boolean
  pricing_version?: number
  synced_at?: string
  expires_at?: string
  stale: boolean
  configured: boolean
  sales_block_reason?: string
  fx_unavailable?: boolean
}

export const adminAPI = {
	getKafudaCatalog: () => api.get('/admin/kafuda-gpt/catalog'),
	syncKafudaCatalog: () => api.post('/admin/kafuda-gpt/catalog/sync', {}),
  getKafudaConfig: () => api.get('/admin/kafuda-gpt/config'),
  updateKafudaConfig: (data: KafudaConfigUpdatePayload) => api.put('/admin/kafuda-gpt/config', data),
  testKafudaConfig: (data?: KafudaConfigUpdatePayload) => api.post('/admin/kafuda-gpt/config/test', data ?? {}),
  getAvanfinityDirectCatalog: () => api.get('/admin/avanfinity/direct/catalog'),
  syncAvanfinityDirectCatalog: () => api.post('/admin/avanfinity/direct/catalog/sync', {}),
  getAvanfinityDirectConfig: () => api.get('/admin/avanfinity/direct/config'),
  updateAvanfinityDirectConfig: (data: AvanfinityDirectConfigUpdatePayload) => api.put('/admin/avanfinity/direct/config', data),
  testAvanfinityDirectConfig: (data?: AvanfinityDirectConfigUpdatePayload) => api.post('/admin/avanfinity/direct/config/test', data ?? {}),
  getQuefaConfig: () => api.get('/admin/quefa/config'),
  updateQuefaConfig: (data: QuefaConfigUpdatePayload) => api.put('/admin/quefa/config', data),
  testQuefaConfig: (data?: QuefaConfigUpdatePayload) => api.post('/admin/quefa/config/test', data ?? {}),
  getQuefaCatalog: () => api.get('/admin/quefa/catalog'),
  syncQuefaCatalog: () => api.post('/admin/quefa/catalog/sync', {}),
  getOrderQuefaStatus: (id: number) => api.get(`/admin/orders/${id}/quefa`),
  syncOrderQuefaStatus: (id: number) => api.post(`/admin/orders/${id}/quefa/sync`, {}),
  markOrderQuefaReview: (id: number, remark: string) => api.post(`/admin/orders/${id}/quefa/mark-review`, { remark }),
  login: (data: AdminLoginRequest) => api.post('/admin/login', data),
  verify2FA: (data: Verify2FAPayload) => api.post('/admin/login/verify-2fa', data),
  // 合规声明
  getComplianceStatus: () => api.get('/admin/compliance/status'),
  acknowledgeCompliance: (data: ComplianceAcknowledgePayload) =>
    api.post('/admin/compliance/acknowledge', data),
  get2FAStatus: () => api.get('/admin/2fa/status'),
  setup2FA: () => api.post('/admin/2fa/setup', {}),
  enable2FA: (data: { code: string }) => api.post('/admin/2fa/enable', data),
  disable2FA: (data: { code?: string; recovery_code?: string }) => api.post('/admin/2fa/disable', data),
  regenerateRecoveryCodes: (data: { code: string }) => api.post('/admin/2fa/recovery-codes/regenerate', data),
  resetAdmin2FA: (id: number) => api.post(`/admin/authz/admins/${id}/2fa/reset`, {}),
  getAuthzMe: (loginToken?: string) => api.get('/admin/authz/me', { loginToken }),
  listAuthzRoles: () => api.get('/admin/authz/roles', { params: { include_metadata: true } }),
  listAuthzAdmins: () => api.get("/admin/authz/admins"),
  listAdminAPITokens: (id: number) => api.get(`/admin/authz/admins/${id}/api-tokens`),
  createAdminAPIToken: (id: number, data: CreateAdminAPITokenRequest) => api.post(`/admin/authz/admins/${id}/api-tokens`, data),
  revokeAdminAPIToken: (id: number, tokenId: number) => api.delete(`/admin/authz/admins/${id}/api-tokens/${tokenId}`),
  rotateAdminAPIToken: (id: number, tokenId: number) => api.post(`/admin/authz/admins/${id}/api-tokens/${tokenId}/rotate`),
  createAuthzAdmin: (data: AuthzCreateAdminRequest) => api.post("/admin/authz/admins", data),
  updateAuthzAdmin: (id: number, data: AuthzUpdateAdminRequest) => api.put(`/admin/authz/admins/${id}`, data),
  deleteAuthzAdmin: (id: number) => api.delete(`/admin/authz/admins/${id}`),
  listAuthzAuditLogs: (params?: Record<string, unknown>) => api.get("/admin/authz/audit-logs", { params }),
  listAuthzPermissionCatalog: () => api.get("/admin/authz/permissions/catalog"),
  createAuthzRole: (data: { role: string }) => api.post('/admin/authz/roles', data),
  deleteAuthzRole: (role: string) => api.delete(`/admin/authz/roles/${encodeURIComponent(role)}`),
  getAuthzRolePolicies: (role: string) => api.get(`/admin/authz/roles/${encodeURIComponent(role)}/policies`),
  grantAuthzPolicy: (data: { role: string; object: string; action: string }) => api.post('/admin/authz/policies', data),
  revokeAuthzPolicy: (data: { role: string; object: string; action: string }) => api.delete('/admin/authz/policies', { data }),
  getAuthzAdminRoles: (id: number) => api.get(`/admin/authz/admins/${id}/roles`),
  setAuthzAdminRoles: (id: number, data: { roles: string[] }) => api.put(`/admin/authz/admins/${id}/roles`, data),
  upload: (formData: FormData, scene = 'common') => {
    const payload = new FormData()
    formData.forEach((value, key) => {
      payload.append(key, value)
    })
    payload.append('scene', scene)
    return api.post('/admin/upload', payload)
  },
  // 素材管理
  getMedia: (params?: Record<string, unknown>) => api.get('/admin/media', { params }),
  updateMedia: (id: number, data: { name: string }) => api.put(`/admin/media/${id}`, data),
  deleteMedia: (id: number) => api.delete(`/admin/media/${id}`),
  batchDeleteMedia: (ids: number[]) => api.post('/admin/media/batch-delete', { ids }),

  getProducts: (params?: Record<string, unknown>) => api.get('/admin/products', { params }),
  getProduct: (id: number) => api.get(`/admin/products/${id}`),
  createProduct: (data: Partial<AdminProduct>) => api.post('/admin/products', data),
  updateProduct: (id: number, data: Partial<AdminProduct>) => api.put(`/admin/products/${id}`, data),
  patchProduct: (id: number, data: { is_active?: boolean; sort_order?: number; category_id?: number }) => api.patch(`/admin/products/${id}`, data),
  updateProductWholesalePrices: (id: number, data: { wholesale_prices: AdminWholesalePrice[] }) =>
    api.patch(`/admin/products/${id}/wholesale-prices`, data),
  deleteProduct: (id: number) => api.delete(`/admin/products/${id}`),
  batchUpdateProductStatus: (ids: number[], isActive: boolean) => api.post('/admin/products/batch-status', { ids, is_active: isActive }),
  batchUpdateProductCategory: (ids: number[], categoryId: number) => api.post('/admin/products/batch-category', { ids, category_id: categoryId }),
  batchUpdateProductStockDisplay: (ids: number[], stockDisplayMode: string) =>
    api.post('/admin/products/batch-stock-display', { ids, stock_display_mode: stockDisplayMode }),
  batchUpdateProductPurchaseType: (ids: number[], purchaseType: string) =>
    api.post('/admin/products/batch-purchase-type', { ids, purchase_type: purchaseType }),
  batchDeleteProducts: (ids: number[]) => api.post('/admin/products/batch-delete', { ids }),
  getCategories: (params?: Record<string, unknown>) => api.get('/admin/categories', { params }),
  createCategory: (data: Partial<AdminCategory>) => api.post('/admin/categories', data),
  updateCategory: (id: number, data: Partial<AdminCategory>) => api.put(`/admin/categories/${id}`, data),
  patchCategoryActive: (id: number, isActive: boolean) => api.patch(`/admin/categories/${id}/active`, { is_active: isActive }),
  deleteCategory: (id: number) => api.delete(`/admin/categories/${id}`),
  getPosts: (params?: Record<string, unknown>) => api.get('/admin/posts', { params }),
  getPost: (id: number) => api.get(`/admin/posts/${id}`),
  createPost: (data: Partial<AdminPost> & { product_ids?: number[] }) => api.post('/admin/posts', data),
  updatePost: (id: number, data: Partial<AdminPost> & { product_ids?: number[] }) => api.put(`/admin/posts/${id}`, data),
  deletePost: (id: number) => api.delete(`/admin/posts/${id}`),
  getPostRelatedProducts: (id: number) => api.get(`/admin/posts/${id}/products`),
  updatePostTaxonomy: (data: PostTaxonomyUpdate) => api.patch('/admin/posts/batch-taxonomy', data),
  getPostTags: (params?: Record<string, unknown>) => api.get('/admin/post-tags', { params }),
  createPostTag: (data: PostTagInput) => api.post('/admin/post-tags', data),
  updatePostTag: (id: number, data: PostTagInput) => api.put(`/admin/post-tags/${id}`, data),
  patchPostTagStatus: (id: number, is_active: boolean) => api.patch(`/admin/post-tags/${id}/status`, { is_active }),
  deletePostTag: (id: number) => api.delete(`/admin/post-tags/${id}`),
  mergePostTag: (id: number, data: { target_id: number; preview: true } | { target_id: number; preview: false; token: string }) =>
    api.post(`/admin/post-tags/${id}/merge`, data),
  getBanners: (params?: Record<string, unknown>) => api.get('/admin/banners', { params }),
  getBanner: (id: number) => api.get(`/admin/banners/${id}`),
  createBanner: (data: Partial<AdminBanner>) => api.post('/admin/banners', data),
  updateBanner: (id: number, data: Partial<AdminBanner>) => api.put(`/admin/banners/${id}`, data),
  deleteBanner: (id: number) => api.delete(`/admin/banners/${id}`),
  getSettings: (params?: Record<string, unknown>) => api.get('/admin/settings', { params }),
  updateSettings: (data: Record<string, unknown>) => api.put('/admin/settings', data),
  getHomeAnnouncement: () => api.get('/admin/settings', { params: { key: 'home_announcement' } }),
  updateHomeAnnouncement: (value: Record<string, unknown>) => api.put('/admin/settings', { key: 'home_announcement', value }),
  getSMTPSettings: () => api.get('/admin/settings/smtp'),
  updateSMTPSettings: (data: Record<string, unknown>) => api.put('/admin/settings/smtp', data),
  testSMTPSettings: (data: Record<string, unknown>) => api.post('/admin/settings/smtp/test', data),
  getCaptchaSettings: () => api.get('/admin/settings/captcha'),
  updateCaptchaSettings: (data: Record<string, unknown>) => api.put('/admin/settings/captcha', data),
  getTelegramAuthSettings: () => api.get('/admin/settings/telegram-auth'),
  updateTelegramAuthSettings: (data: Record<string, unknown>) => api.put('/admin/settings/telegram-auth', data),
  getGoogleAuthSettings: () => api.get('/admin/settings/google-auth'),
  updateGoogleAuthSettings: (data: Record<string, unknown>) => api.put('/admin/settings/google-auth', data),
  getOrderEmailTemplateSettings: () => api.get('/admin/settings/order-email-template'),
  updateOrderEmailTemplateSettings: (data: Record<string, unknown>) => api.put('/admin/settings/order-email-template', data),
  resetOrderEmailTemplateSettings: () => api.post('/admin/settings/order-email-template/reset'),
  getNotificationCenterSettings: () => api.get('/admin/settings/notification-center'),
  updateNotificationCenterSettings: (data: Record<string, unknown>) => api.put('/admin/settings/notification-center', data),
  listNotificationLogs: (params?: Record<string, unknown>) => api.get('/admin/settings/notification-center/logs', { params }),
  testNotificationCenterSettings: (data: Record<string, unknown>) => api.post('/admin/settings/notification-center/test', data),
  getAffiliateSettings: () => api.get('/admin/settings/affiliate'),
  updateAffiliateSettings: (data: AdminAffiliateSetting) => api.put('/admin/settings/affiliate', data),
  getAffiliateRebateBar: () => api.get('/admin/settings/affiliate/rebate-bar'),
  updateAffiliateRebateBar: (data: AffiliateRebateBarSetting) => api.put('/admin/settings/affiliate/rebate-bar', data),
  getPublicConfig: () => api.get('/public/config'),
  getImageCaptcha: () => api.get('/public/captcha/image'),
  getSystemVersion: () => api.get('/admin/system/version'),
  checkSystemUpdate: (params?: { owner?: string; repo?: string }) =>
    api.get('/admin/system/version/check', { params }),
  getUpdateCapability: () => api.get('/admin/system/update/capability'),
  getUpdateStatus: () => api.get('/admin/system/update/status'),
  startSystemUpdate: () => api.post('/admin/system/update/start'),
  // force：迁移已开始或元数据不可信时，确认风险后强制回滚
  rollbackSystemUpdate: (data?: { force?: boolean }) =>
    api.post('/admin/system/update/rollback', data ?? {}),
  restartSystemService: () => api.post('/admin/system/restart'),
  getDashboardOverview: (params?: Record<string, unknown>) => api.get('/admin/dashboard/overview', { params }),
  getDashboardTrends: (params?: Record<string, unknown>) => api.get('/admin/dashboard/trends', { params }),
  getDashboardRankings: (params?: Record<string, unknown>) => api.get('/admin/dashboard/rankings', { params }),
  getDashboardInventoryAlerts: () => api.get('/admin/dashboard/inventory-alerts'),
  updatePassword: (data: { old_password: string; new_password: string }) => api.put('/admin/password', data),
  getOrders: (params?: Record<string, unknown>) => api.get('/admin/orders', { params }),
  getOrder: (id: number) => api.get(`/admin/orders/${id}`),
  completeDirectOrder: (childID: number, attemptID: number) => api.post(`/admin/orders/${childID}/direct-complete`, { attempt_id: attemptID, confirmed: true }),
  confirmDirectUpstreamCompletion: (childID: number, attemptID: number) => api.post(`/admin/orders/${childID}/direct-confirm-upstream`, { attempt_id: attemptID, confirmed: true }),
  releaseDirectOrder: (childID: number, attemptID: number) => api.post(`/admin/orders/${childID}/direct-release`, { attempt_id: attemptID, confirmed: true }),
  reconcileDirectOrder: (childID: number, attemptID: number, upstreamOrderID: string) =>
    api.post(`/admin/orders/${childID}/direct-reconcile`, { attempt_id: attemptID, upstream_order_id: upstreamOrderID }),
  updateOrderStatus: (id: number, data: { status: string }) => api.patch(`/admin/orders/${id}`, data),
  createFulfillment: (data: Partial<AdminFulfillment>) => api.post('/admin/fulfillments', data),
  downloadFulfillment: (orderId: number) => api.get(`/admin/orders/${orderId}/fulfillment/download`, { blob: true }),
  getPayments: (params?: Record<string, unknown>) => api.get('/admin/payments', { params }),
  getPayment: (id: number) => api.get(`/admin/payments/${id}`),
  exportPayments: (params?: Record<string, unknown>) => api.get('/admin/payments/export', { params, blob: true }),
  createPaymentChannel: (data: Partial<AdminPaymentChannel>) => api.post('/admin/payment-channels', data),
  getPaymentChannels: (params?: Record<string, unknown>) => api.get('/admin/payment-channels', { params }),
  getPaymentChannel: (id: number) => api.get(`/admin/payment-channels/${id}`),
  testWechatPayPublicKey: (id: number) => api.post(`/admin/payment-channels/${id}/wechatpay-public-key-test`, {}),
  updatePaymentChannel: (id: number, data: Partial<AdminPaymentChannel>) => api.put(`/admin/payment-channels/${id}`, data),
  deletePaymentChannel: (id: number) => api.delete(`/admin/payment-channels/${id}`),
  getUsers: (params?: Record<string, unknown>) => api.get('/admin/users', { params }),
  getUserLoginLogs: (params?: Record<string, unknown>) => api.get('/admin/user-login-logs', { params }),
  getUser: (id: number) => api.get(`/admin/users/${id}`),
  getUserWallet: (id: number) => api.get(`/admin/users/${id}/wallet`),
  getUserWalletTransactions: (id: number, params?: Record<string, unknown>) =>
    api.get(`/admin/users/${id}/wallet/transactions`, { params }),
  getWalletRecharge: (id: number) => api.get(`/admin/wallet/recharges/${id}`),
  manualConfirmRecharge: (id: number, payload: { payment_id: number; provider_ref?: string; remark?: string }) => api.post(`/admin/wallet/recharges/${id}/manual-confirm-payment`, payload),
  manualRefundRecharge: (id: number, payload: { amount: string; remark?: string; request_id: string; payment_fee_refunded: boolean }) => api.post(`/admin/wallet/recharges/${id}/manual-refund`, payload),

  getWalletRecharges: (params?: Record<string, unknown>) =>
    api.get('/admin/wallet/recharges', { params }),
  adjustUserWallet: (id: number, data: AdminAdjustWalletPayload) =>
    api.post(`/admin/users/${id}/wallet/adjust`, data),
  updateUser: (id: number, data: Partial<AdminUser>) => api.put(`/admin/users/${id}`, data),
  unbindUserTelegram: (id: number) => api.delete(`/admin/users/${id}/oauth/telegram`),
  unbindUserGoogle: (id: number) => api.delete(`/admin/users/${id}/oauth/google`),
  resetUser2FA: (id: number) => api.delete(`/admin/users/${id}/2fa`),
  batchUpdateUserStatus: (data: { user_ids: number[]; status: string }) => api.put('/admin/users/batch-status', data),
  getUserCouponUsages: (id: number, params?: Record<string, unknown>) => api.get(`/admin/users/${id}/coupon-usages`, { params }),
  getAffiliateUsers: (params?: Record<string, unknown>) => api.get('/admin/affiliates/users', { params }),
  updateAffiliateUserStatus: (id: number, data: { status: string }) =>
    api.patch(`/admin/affiliates/users/${id}/status`, data),
  batchUpdateAffiliateUserStatus: (data: { profile_ids: number[]; status: string }) =>
    api.patch('/admin/affiliates/users/batch-status', data),
  getAffiliateCommissions: (params?: Record<string, unknown>) => api.get('/admin/affiliates/commissions', { params }),
  getAffiliateWithdraws: (params?: Record<string, unknown>) => api.get('/admin/affiliates/withdraws', { params }),
  rejectAffiliateWithdraw: (id: number, data: { reason?: string }) => api.post(`/admin/affiliates/withdraws/${id}/reject`, data),
  payAffiliateWithdraw: (id: number) => api.post(`/admin/affiliates/withdraws/${id}/pay`, {}),
  getResellerOperationsOverview: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/operations/overview', { params }),
  getResellerOperationsFinance: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/operations/finance', { params }),
  getResellerLedgerEntries: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/ledger-entries', { params }),
  getResellerBalanceAccounts: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/balance-accounts', { params }),
  getResellerWithdraws: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/withdraws', { params }),
  rejectResellerWithdraw: (id: number, data: { reason?: string }) =>
    api.post(`/admin/resellers/withdraws/${id}/reject`, data),
  payResellerWithdraw: (id: number, data?: { fee_amount?: string }) =>
    api.post(`/admin/resellers/withdraws/${id}/pay`, data ?? {}),
  getResellerProfiles: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/profiles', { params }),
  getResellerProfile: (id: number) =>
    api.get(`/admin/resellers/profiles/${id}`),
  updateResellerProfile: (id: number, data: AdminResellerProfileUpdatePayload) =>
    api.put(`/admin/resellers/profiles/${id}`, data),
  assignResellerSystemDomain: (id: number, data: AdminResellerSystemDomainPayload) =>
    api.put(`/admin/resellers/profiles/${id}/system-domain`, data),
  approveResellerProfile: (id: number, data: AdminResellerProfileApprovePayload) =>
    api.post(`/admin/resellers/profiles/${id}/approve`, data),
  rejectResellerProfile: (id: number, data: AdminResellerReasonPayload) =>
    api.post(`/admin/resellers/profiles/${id}/reject`, data),
  disableResellerProfile: (id: number, data: AdminResellerReasonPayload) =>
    api.post(`/admin/resellers/profiles/${id}/disable`, data),
  restoreResellerProfile: (id: number) =>
    api.post(`/admin/resellers/profiles/${id}/restore`, {}),
  getResellerDomains: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/domains', { params }),
  approveResellerDomain: (id: number) =>
    api.post(`/admin/resellers/domains/${id}/approve`, {}),
  disableResellerDomain: (id: number) =>
    api.post(`/admin/resellers/domains/${id}/disable`, {}),
  setPrimaryResellerDomain: (id: number) =>
    api.post(`/admin/resellers/domains/${id}/set-primary`, {}),
  getResellerSiteConfigs: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/site-configs', { params }),
  getResellerSiteConfig: (resellerId: number) =>
    api.get(`/admin/resellers/site-configs/${resellerId}`),
  updateResellerSiteConfig: (resellerId: number, data: AdminResellerSiteConfigPayload) =>
    api.put(`/admin/resellers/site-configs/${resellerId}`, data),
  resetResellerSiteConfig: (resellerId: number) =>
    api.post(`/admin/resellers/site-configs/${resellerId}/reset`, {}),
  getResellerProductSettings: (params?: Record<string, unknown>) =>
    api.get('/admin/resellers/product-settings', { params }),
  getResellerProductSetting: (resellerId: number, productId: number) =>
    api.get(`/admin/resellers/product-settings/${resellerId}/${productId}`),
  updateResellerProductSettings: (
    resellerId: number,
    productId: number,
    data: AdminResellerProductSettingUpdatePayload,
  ) => api.put(`/admin/resellers/product-settings/${resellerId}/${productId}`, data),
  previewResellerProductSettings: (
    resellerId: number,
    productId: number,
    data: AdminResellerProductSettingUpdatePayload,
  ) => api.post(`/admin/resellers/product-settings/${resellerId}/${productId}/preview`, data),
  resetResellerProductSetting: (resellerId: number, productId: number, skuId = 0) =>
    api.delete(`/admin/resellers/product-settings/${resellerId}/${productId}`, { params: { sku_id: skuId } }),
  refundOrderToWallet: (id: number, data: AdminRefundToWalletPayload) =>
    api.post(`/admin/orders/${id}/refund-to-wallet`, data),
  manualRefundOrder: (id: number, data: AdminManualRefundPayload) =>
    api.post(`/admin/orders/${id}/manual-refund`, data),
  refundDirectOrderToWallet: (id: number, data: AdminRefundToWalletPayload & { attempt_id: number; confirmed: true }) =>
    api.post(`/admin/orders/${id}/direct-refund-to-wallet`, data),
  manualRefundDirectOrder: (id: number, data: AdminManualRefundPayload & { attempt_id: number; confirmed: true }) =>
    api.post(`/admin/orders/${id}/direct-manual-refund`, data),
  manualConfirmOrderPayment: (id: number, data: AdminManualConfirmPaymentPayload) =>
    api.post(`/admin/orders/${id}/manual-confirm-payment`, data),
  updateOrderInvoiceStatus: (id: number, invoice_status: string) =>
    api.patch(`/admin/orders/${id}/invoice-status`, { invoice_status }),
  updateOrderInvoiceInfo: (
    id: number,
    data: { invoice_type?: 'normal' | 'special'; title: string; tax_no?: string; email: string; remark?: string },
  ) => api.patch(`/admin/orders/${id}/invoice-info`, data),
  updateOrderInvoiceReissue: (
    id: number,
    data: { invoice_reissue_enabled: boolean; invoice_reissue_payment_channel_ids: number[] },
  ) => api.patch(`/admin/orders/${id}/invoice-reissue`, data),
  searchInvoiceTitles: (q: string) =>
    api.get('/admin/orders/invoice-titles', { params: { q } }),
  getInvoiceLookupSettings: () => api.get('/admin/settings/invoice-lookup'),
  updateInvoiceLookupSettings: (data: {
    enabled: boolean
    provider: string
    endpoint_url: string
    api_key?: string
    clear_api_key?: boolean
    auth_header?: string
    auth_prefix?: string
    query_param?: string
    timeout_seconds?: number
  }) => api.put('/admin/settings/invoice-lookup', data),
  testInvoiceLookupSettings: (keyword: string) =>
    api.post('/admin/settings/invoice-lookup/test', { keyword }),
  uploadOrderInvoiceFile: (id: number, formData: FormData) =>
    api.post(`/admin/orders/${id}/invoice-file`, formData),
  downloadOrderInvoiceFile: (id: number) =>
    api.get(`/admin/orders/${id}/invoice-file`, { blob: true }),
  resendOrderInvoiceEmail: (id: number) =>
    api.post(`/admin/orders/${id}/invoice-send-email`),
  selfRefunds: (params: Record<string, unknown>) => api.get('/admin/self-refunds', { params }),
  selfRefundPolicy: () => api.get('/admin/settings/self-refunds'),
  saveSelfRefundPolicy: (body: object) => api.put('/admin/settings/self-refunds', body),
  decideSelfRefund: (id: number, body: object) => api.post('/admin/self-refunds/' + id, body),
  getOrderRefunds: (params?: Record<string, unknown>) => api.get('/admin/order-refunds', { params }),
  getOrderRefund: (id: number) => api.get(`/admin/order-refunds/${id}`),
  updateOrderRefundPaymentFee: (id: number, data: AdminUpdateRefundPaymentFeePayload) =>
    api.patch(`/admin/order-refunds/${id}/payment-fee`, data),
  createCoupon: (data: Partial<AdminCoupon>) => api.post('/admin/coupons', data),
  getCoupons: (params?: Record<string, unknown>) => api.get('/admin/coupons', { params }),
  updateCoupon: (id: number, data: Partial<AdminCoupon>) => api.put(`/admin/coupons/${id}`, data),
  deleteCoupon: (id: number) => api.delete(`/admin/coupons/${id}`),
  generateGiftCards: (data: AdminGenerateGiftCardsPayload) =>
    api.post('/admin/gift-cards/generate', data),
  getGiftCards: (params?: Record<string, unknown>) => api.get('/admin/gift-cards', { params }),
  updateGiftCard: (id: number, data: AdminUpdateGiftCardPayload) => api.put(`/admin/gift-cards/${id}`, data),
  deleteGiftCard: (id: number) => api.delete(`/admin/gift-cards/${id}`),
  batchUpdateGiftCardStatus: (data: AdminBatchGiftCardStatusPayload) =>
    api.patch('/admin/gift-cards/batch-status', data),
  exportGiftCards: (data: AdminExportGiftCardsPayload) =>
    api.post('/admin/gift-cards/export', data, { blob: true }),
  generateInviteCodes: (data: AdminGenerateInviteCodesPayload) =>
    api.post('/admin/invite-codes/generate', data),
  getInviteCodes: (params?: Record<string, unknown>) => api.get('/admin/invite-codes', { params }),
  updateInviteCode: (id: number, data: AdminUpdateInviteCodePayload) => api.put(`/admin/invite-codes/${id}`, data),
  deleteInviteCode: (id: number) => api.delete(`/admin/invite-codes/${id}`),
  getInviteCodeUsers: (id: number, params?: Record<string, unknown>) =>
    api.get(`/admin/invite-codes/${id}/users`, { params }),
  createPromotion: (data: Partial<AdminPromotion>) => api.post('/admin/promotions', data),
  getPromotions: (params?: Record<string, unknown>) => api.get('/admin/promotions', { params }),
  updatePromotion: (id: number, data: Partial<AdminPromotion>) => api.put(`/admin/promotions/${id}`, data),
  deletePromotion: (id: number) => api.delete(`/admin/promotions/${id}`),

  // 会员等级
  getMemberLevels: (params?: Record<string, unknown>) => api.get('/admin/member-levels', { params }),
  createMemberLevel: (data: Partial<AdminMemberLevel>) => api.post('/admin/member-levels', data),
  updateMemberLevel: (id: number, data: Partial<AdminMemberLevel>) => api.put(`/admin/member-levels/${id}`, data),
  deleteMemberLevel: (id: number) => api.delete(`/admin/member-levels/${id}`),
  getMemberLevelPrices: (productId: number) => api.get('/admin/member-level-prices', { params: { product_id: productId } }),
  batchUpsertMemberLevelPrices: (data: { prices: Partial<AdminMemberLevelPrice>[] }) => api.post('/admin/member-level-prices/batch', data),
  deleteMemberLevelPrice: (id: number) => api.delete(`/admin/member-level-prices/${id}`),
  getUserProductPrices: (params: { user_id: number; page?: number; page_size?: number }) => api.get('/admin/member-user-prices', { params }),
  batchUpsertUserProductPrices: (data: { prices: { user_id: number; product_id: number; sku_id: number; price_amount: number; discount_rate?: number }[] }) =>
    api.post('/admin/member-user-prices/batch', data),
  deleteUserProductPrice: (id: number) => api.delete(`/admin/member-user-prices/${id}`),
  setUserMemberLevel: (userId: number, memberLevelId: number) => api.put(`/admin/users/${userId}/member-level`, { member_level_id: memberLevelId }),
  backfillMemberLevels: () => api.post('/admin/member-levels/backfill'),
  createCardSecretBatch: (data: { product_id: number; sku_id?: number; name?: string; secrets: string[]; batch_no?: string; note?: string; deduplicate?: boolean }) => api.post('/admin/card-secrets/batch', data),
  importCardSecretCSV: (formData: FormData) =>
    api.post('/admin/card-secrets/import', formData),
  getCardSecrets: (params?: Record<string, unknown>) => api.get('/admin/card-secrets', { params }),
  updateCardSecret: (id: number, data: Partial<AdminCardSecret>) => api.put(`/admin/card-secrets/${id}`, data),
  batchUpdateCardSecretStatus: (data: AdminBatchCardSecretStatusPayload) =>
    api.patch('/admin/card-secrets/batch-status', data),
  batchDeleteCardSecrets: (data: AdminBatchCardSecretDeletePayload) =>
    api.post('/admin/card-secrets/batch-delete', data),
  exportCardSecrets: (data: AdminExportCardSecretsPayload) =>
    api.post('/admin/card-secrets/export', data, { blob: true }),
  exportAvailableCardSecrets: (data: AdminExportAvailableCardSecretsPayload) =>
    api.post('/admin/card-secrets/export-available', data, { blob: true }),
  getCardSecretStats: (params?: Record<string, unknown>) => api.get('/admin/card-secrets/stats', { params }),
  getCardSecretBatches: (params?: Record<string, unknown>) => api.get('/admin/card-secrets/batches', { params }),
  getCardSecretTemplate: () => api.get('/admin/card-secrets/template'),
  // Site Connections
  getSiteConnections: (params?: Record<string, unknown>) => api.get('/admin/site-connections', { params }),
  getSiteConnection: (id: number) => api.get(`/admin/site-connections/${id}`),
  createSiteConnection: (data: Partial<AdminSiteConnection>) => api.post('/admin/site-connections', data),
  updateSiteConnection: (id: number, data: Partial<AdminSiteConnection>) => api.put(`/admin/site-connections/${id}`, data),
  deleteSiteConnection: (id: number) => api.delete(`/admin/site-connections/${id}`),
  pingSiteConnection: (id: number) => api.post(`/admin/site-connections/${id}/ping`),
  updateSiteConnectionStatus: (id: number, data: { is_active?: boolean; status?: string }) => api.put(`/admin/site-connections/${id}/status`, data),
  reapplyConnectionMarkup: (id: number) => api.post(`/admin/site-connections/${id}/reapply-markup`),
  // Product Mappings
  getProductMappings: (params?: Record<string, unknown>) => api.get('/admin/product-mappings', { params }),
  getProductMapping: (id: number) => api.get(`/admin/product-mappings/${id}`),
  importUpstreamProduct: (data: Record<string, unknown>) => api.post('/admin/product-mappings/import', data),
  batchImportUpstreamProducts: (data: Record<string, unknown>) => api.post('/admin/product-mappings/batch-import', data),
  syncProductMapping: (id: number) => api.post(`/admin/product-mappings/${id}/sync`),
  updateProductMappingStatus: (id: number, data: { is_active: boolean }) => api.put(`/admin/product-mappings/${id}/status`, data),
  deleteProductMapping: (id: number) => api.delete(`/admin/product-mappings/${id}`),
  batchSyncProductMappings: (ids: number[]) => api.post('/admin/product-mappings/batch-sync', { ids }),
  batchUpdateProductMappingStatus: (ids: number[], isActive: boolean) => api.post('/admin/product-mappings/batch-status', { ids, is_active: isActive }),
  batchDeleteProductMappings: (ids: number[]) => api.post('/admin/product-mappings/batch-delete', { ids }),
  getUpstreamProducts: (params?: Record<string, unknown>) => api.get('/admin/upstream-products', { params }),
  getUpstreamCategories: (params: { connection_id: string }) => api.get('/admin/upstream-categories', { params }),
  getUpstreamCategoryCounts: (params: { connection_id: string }) => api.get('/admin/upstream-category-counts', { params }),
  batchImportByCategory: (data: Record<string, unknown>) => api.post('/admin/product-mappings/batch-import-by-category', data),
  // Procurement Orders
  getProcurementOrders: (params?: Record<string, unknown>) => api.get('/admin/procurement-orders', { params }),
  getProcurementOrderStats: (params?: Record<string, unknown>) => api.get('/admin/procurement-orders/stats', { params }),
  getProcurementOrder: (id: number) => api.get(`/admin/procurement-orders/${id}`),
  downloadProcurementUpstreamPayload: (id: number) => api.get(`/admin/procurement-orders/${id}/upstream-payload/download`, { blob: true }),
  retryProcurementOrder: (id: number) => api.post(`/admin/procurement-orders/${id}/retry`),
  cancelProcurementOrder: (id: number) => api.post(`/admin/procurement-orders/${id}/cancel`),

  // 对账管理
  runReconciliation: (data: { connection_id: number; type: string; time_range_start: string; time_range_end: string }) => api.post('/admin/reconciliation/run', data),
  getReconciliationJobs: (params?: Record<string, unknown>) => api.get('/admin/reconciliation/jobs', { params }),
  getReconciliationJob: (id: number, params?: Record<string, unknown>) => api.get(`/admin/reconciliation/jobs/${id}`, { params }),
  resolveReconciliationItem: (id: number, data: { resolution?: string; remark?: string }) => api.put(`/admin/reconciliation/items/${id}/resolve`, data),

  // API 凭证管理
  getApiCredentials: (params?: Record<string, unknown>) => api.get('/admin/api-credentials', { params }),
  getApiCredential: (id: number) => api.get(`/admin/api-credentials/${id}`),
  approveApiCredential: (id: number) => api.post(`/admin/api-credentials/${id}/approve`),
  rejectApiCredential: (id: number, data: { reason: string }) => api.post(`/admin/api-credentials/${id}/reject`, data),
  updateApiCredentialStatus: (id: number, data: { is_active: boolean }) => api.put(`/admin/api-credentials/${id}/status`, data),
  deleteApiCredential: (id: number) => api.delete(`/admin/api-credentials/${id}`),

  // Channel Clients (Bot Clients)
  getChannelClients: () => api.get('/admin/channel-clients'),
  createChannelClient: (data: { name: string; channel_type: string; description?: string; bot_token?: string; callback_url?: string }) => api.post('/admin/channel-clients', data),
  getChannelClient: (id: number) => api.get(`/admin/channel-clients/${id}`),
  updateChannelClient: (id: number, data: { name?: string; description?: string; bot_token?: string; callback_url?: string }) => api.put(`/admin/channel-clients/${id}`, data),
  updateChannelClientStatus: (id: number, data: { status: number }) => api.put(`/admin/channel-clients/${id}/status`, data),
  resetChannelClientSecret: (id: number) => api.post(`/admin/channel-clients/${id}/reset-secret`),
  deleteChannelClient: (id: number) => api.delete(`/admin/channel-clients/${id}`),

  // Telegram Bot Settings
  getTelegramBotSettings: () => api.get('/admin/settings/telegram-bot'),
  updateTelegramBotSettings: (data: Record<string, unknown>) => api.put('/admin/settings/telegram-bot', data),
  getTelegramBroadcasts: (params?: Record<string, unknown>) =>
    api.get('/admin/telegram-bot/broadcasts', { params }),
  getTelegramBroadcast: (id: number) =>
    api.get(`/admin/telegram-bot/broadcasts/${id}`),
  createTelegramBroadcast: (data: {
    title: string
    recipient_type: string
    user_ids?: number[]
    filters?: Record<string, unknown>
    attachment_url?: string
    attachment_name?: string
    message_html: string
  }) => api.post('/admin/telegram-bot/broadcasts', data),
  deleteTelegramBroadcast: (id: number) => api.delete(`/admin/telegram-bot/broadcasts/${id}`),
  getTelegramBroadcastUsers: (params?: Record<string, unknown>) =>
    api.get('/admin/telegram-bot/users', { params }),

  // 广告代理
  renderAdSlot: (slotCode: string, params?: Record<string, string>) =>
    api.get(`/admin/ads/render/${slotCode}`, { params }),
  reportAdImpression: (data: { tenant: string; client: string; slot_code: string; items: { ad_id: number; impression_token: string }[] }) =>
    api.post('/admin/ads/impression', data),

  // 文章分类
  getPostCategories: (params?: Record<string, unknown>) => api.get('/admin/post-categories', { params }),
  createPostCategory: (data: any) => api.post('/admin/post-categories', data),
  updatePostCategory: (id: number, data: any) => api.put(`/admin/post-categories/${id}`, data),
  deletePostCategory: (id: number) => api.delete(`/admin/post-categories/${id}`),
  patchPostCategoryStatus: (id: number, is_active: boolean) => api.patch(`/admin/post-categories/${id}/status`, { is_active }),

  // 接码服务管理
  getSmsVerifyConfig: () => api.get('/admin/sms-verify/config'),
  updateSmsVerifyConfig: (data: Record<string, unknown>) => api.put('/admin/sms-verify/config', data),
  testSmsVerifyConnection: () => api.post('/admin/sms-verify/test', {}),
  syncSmsVerifyCatalog: () => api.post('/admin/sms-verify/catalog/sync', {}),
  getSmsVerifyCatalog: () => api.get('/admin/sms-verify/catalog'),
  getSmsVerifyOrders: (params?: Record<string, unknown>) => api.get('/admin/sms-verify/orders', { params }),
  refundSmsVerifyOrder: (id: number, data?: { remark?: string }) => api.post(`/admin/sms-verify/orders/${id}/refund`, data || {}),

  // 企业会员认证与专享权益
  getEnterpriseOverview: () => api.get('/admin/enterprise-overview'),
  getEnterpriseSettings: () => api.get('/admin/enterprise-settings'),
  updateEnterpriseSettings: (data: Record<string, unknown>) => api.put('/admin/enterprise-settings', data),
  getEnterprises: (params?: Record<string, unknown>) => api.get('/admin/enterprises', { params }),
  getEnterprise: (id: number) => api.get(`/admin/enterprises/${id}`),
  createEnterprise: (data: Record<string, unknown>) => api.post('/admin/enterprises', data),
  updateEnterprise: (id: number, data: Record<string, unknown>) => api.put(`/admin/enterprises/${id}`, data),
  deleteEnterprise: (id: number) => api.delete(`/admin/enterprises/${id}`),
  getEnterpriseDomains: (id: number) => api.get(`/admin/enterprises/${id}/domains`),
  addEnterpriseDomain: (id: number, data: Record<string, unknown>) => api.post(`/admin/enterprises/${id}/domains`, data),
  batchAddEnterpriseDomains: (id: number, data: { domains?: string[]; raw_text?: string; match_mode?: string; note?: string }) =>
    api.post(`/admin/enterprises/${id}/domains/batch`, data),
  updateEnterpriseDomain: (id: number, domainId: number, data: Record<string, unknown>) =>
    api.put(`/admin/enterprises/${id}/domains/${domainId}`, data),
  deleteEnterpriseDomain: (id: number, domainId: number) =>
    api.delete(`/admin/enterprises/${id}/domains/${domainId}`),
  getEnterprisePrices: (id: number) => api.get(`/admin/enterprises/${id}/prices`),
  batchUpsertEnterprisePrices: (id: number, data: { prices: Array<Record<string, unknown>> }) =>
    api.post(`/admin/enterprises/${id}/prices/batch`, data),
  deleteEnterprisePrice: (id: number, priceId: number) =>
    api.delete(`/admin/enterprises/${id}/prices/${priceId}`),
  getEnterpriseCouponRules: (id: number) => api.get(`/admin/enterprises/${id}/coupon-rules`),
  createEnterpriseCouponRule: (id: number, data: Record<string, unknown>) =>
    api.post(`/admin/enterprises/${id}/coupon-rules`, data),
  updateEnterpriseCouponRule: (id: number, ruleId: number, data: Record<string, unknown>) =>
    api.put(`/admin/enterprises/${id}/coupon-rules/${ruleId}`, data),
  deleteEnterpriseCouponRule: (id: number, ruleId: number) =>
    api.delete(`/admin/enterprises/${id}/coupon-rules/${ruleId}`),
  grantEnterpriseCouponsNow: (id: number, ruleId = 0) =>
    api.post(`/admin/enterprises/${id}/coupon-rules/grant-now`, { rule_id: ruleId }),
  getEnterpriseVerifications: (params?: Record<string, unknown>) =>
    api.get('/admin/enterprise-verifications', { params }),
  revokeEnterpriseVerification: (id: number, reason = '') =>
    api.post(`/admin/enterprise-verifications/${id}/revoke`, { reason }),
  getUserEnterpriseVerification: (userId: number) =>
    api.get(`/admin/users/${userId}/enterprise`),
  getEnterpriseCouponGrants: (params?: Record<string, unknown>) =>
    api.get('/admin/enterprise-coupon-grants', { params }),
  getEnterpriseDomainRequests: (params?: Record<string, unknown>) =>
    api.get('/admin/enterprise-domain-requests', { params }),
  deleteEnterpriseDomainRequest: (domain: string) =>
    api.delete(`/admin/enterprise-domain-requests/${encodeURIComponent(domain)}`),

  // 九宫格抽奖管理
  getLotteries: (params?: Record<string, unknown>) => api.get('/admin/lotteries', { params }),
  getLottery: (id: number) => api.get(`/admin/lotteries/${id}`),
  createLottery: (data: Record<string, unknown>) => api.post('/admin/lotteries', data),
  updateLottery: (id: number, data: Record<string, unknown>) => api.put(`/admin/lotteries/${id}`, data),
  deleteLottery: (id: number) => api.delete(`/admin/lotteries/${id}`),
  importLotteryPrizeCodes: (id: number, prizeId: number, data: { codes?: string[]; raw_lines?: string }) =>
    api.post(`/admin/lotteries/${id}/prizes/${prizeId}/codes/import`, data),
  getLotteryPrizeCodes: (id: number, prizeId: number, params?: Record<string, unknown>) =>
    api.get(`/admin/lotteries/${id}/prizes/${prizeId}/codes`, { params }),
  deleteLotteryPrizeCode: (id: number, prizeId: number, codeId: number) =>
    api.delete(`/admin/lotteries/${id}/prizes/${prizeId}/codes/${codeId}`),
  grantLotteryChances: (id: number, data: { user_id?: number; user_email?: string; chances: number; remark?: string }) =>
    api.post(`/admin/lotteries/${id}/grants`, data),
  getLotteryRecords: (id: number, params?: Record<string, unknown>) =>
    api.get(`/admin/lotteries/${id}/records`, { params }),
}
