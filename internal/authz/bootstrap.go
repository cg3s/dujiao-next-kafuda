package authz

import (
	"fmt"

	"github.com/dujiao-next/internal/plugin/directfulfillment"
	_ "github.com/dujiao-next/internal/plugins/avanfinity"
	_ "github.com/dujiao-next/internal/plugins/kafudagpt"
	_ "github.com/dujiao-next/internal/plugins/orbitcard"
)

// RoleSeed 预置角色定义
type RoleSeed struct {
	Role      string
	Inherits  []string
	Policies  []Policy
	Immutable bool
}

// BuiltinRoleSeeds 系统预置角色矩阵
func BuiltinRoleSeeds() []RoleSeed {
	seeds := []RoleSeed{
		{
			Role: "readonly_auditor",
			Policies: []Policy{
				// 只读审计员只获得明确列出的非敏感概览能力。禁止使用
				// /admin/* 之类通配策略，避免新增 GET 接口时自动泄露密钥、
				// 卡密、交付内容或第三方原始报文。
				{Object: "/admin/dashboard/overview", Action: "GET"},
				{Object: "/admin/dashboard/trends", Action: "GET"},
				{Object: "/admin/dashboard/rankings", Action: "GET"},
				{Object: "/admin/dashboard/inventory-alerts", Action: "GET"},
				{Object: "/admin/enterprise-overview", Action: "GET"},
				{Object: "/admin/compliance/status", Action: "GET"},
				{Object: "/admin/authz/me", Action: "GET"},
				{Object: "/admin/2fa/status", Action: "GET"},
				{Object: "/admin/telegram-staff", Action: "GET"},
				{Object: "/admin/telegram-staff", Action: "PUT"},
				{Object: "/admin/telegram-staff", Action: "DELETE"},
				{Object: "/admin/telegram-staff/link", Action: "POST"},
				{Object: "/admin/telegram-staff/confirm", Action: "POST"},
				{Object: "/admin/ads/render/:slotCode", Action: "GET"},
				{Object: "/admin/password", Action: "PUT"},                       // 所有管理员均可修改自己密码
				{Object: "/admin/auth/refresh", Action: "POST"},                  // 所有管理员均可续期自己的会话
				{Object: "/admin/ads/impression", Action: "POST"},                // 广告曝光埋点，所有管理员可触发
				{Object: "/admin/2fa/setup", Action: "POST"},                     // 自助绑定 2FA
				{Object: "/admin/2fa/enable", Action: "POST"},                    // 自助启用 2FA
				{Object: "/admin/2fa/disable", Action: "POST"},                   // 自助关闭 2FA
				{Object: "/admin/2fa/recovery-codes/regenerate", Action: "POST"}, // 重新生成恢复码
			},
			Immutable: true,
		},
		{
			Role:     "operations",
			Inherits: []string{"readonly_auditor"},
			Policies: []Policy{
				{Object: "/admin/group-buys/campaigns", Action: "GET"},
				{Object: "/admin/group-buys/campaigns/:id", Action: "GET"},
				{Object: "/admin/group-buys/campaigns/:id/metrics", Action: "GET"},
				{Object: "/admin/group-buys/campaigns", Action: "POST"},
				{Object: "/admin/group-buys/campaigns/:id", Action: "PUT"},
				{Object: "/admin/group-buys/campaigns/:id/preview", Action: "POST"},
				{Object: "/admin/group-buys/campaigns/:id/status", Action: "POST"},
				{Object: "/admin/group-buys/approvals", Action: "POST"},
				{Object: "/admin/products", Action: "*"},
				{Object: "/admin/products/:id", Action: "*"},
				{Object: "/admin/products/:id/wholesale-prices", Action: "PATCH"},
				{Object: "/admin/categories", Action: "*"},
				{Object: "/admin/categories/:id", Action: "*"},
				{Object: "/admin/categories/:id/active", Action: "PATCH"},
				{Object: "/admin/posts", Action: "*"},
				{Object: "/admin/posts/:id", Action: "*"},
				{Object: "/admin/posts/:id/products", Action: "GET"},
				{Object: "/admin/post-tags", Action: "GET"},
				{Object: "/admin/post-tags", Action: "POST"},
				{Object: "/admin/post-tags/:id", Action: "PUT"},
				{Object: "/admin/post-tags/:id", Action: "DELETE"},
				{Object: "/admin/post-tags/:id/status", Action: "PATCH"},
				{Object: "/admin/post-tags/:id/merge", Action: "POST"},
				{Object: "/admin/banners", Action: "*"},
				{Object: "/admin/banners/:id", Action: "*"},
				{Object: "/admin/coupons", Action: "*"},
				{Object: "/admin/coupons/:id", Action: "*"},
				{Object: "/admin/promotions", Action: "*"},
				{Object: "/admin/promotions/:id", Action: "*"},
				{Object: "/admin/points/settings", Action: "GET"},
				{Object: "/admin/points/settings", Action: "PUT"},
				{Object: "/admin/points/campaigns", Action: "GET"},
				{Object: "/admin/points/campaigns", Action: "POST"},
				{Object: "/admin/points/campaigns/:id", Action: "PUT"},
				{Object: "/admin/points/campaigns/:id/import", Action: "POST"},
				{Object: "/admin/points/batches", Action: "GET"},
				{Object: "/admin/points/redemptions", Action: "GET"},
				{Object: "/admin/points/ledger", Action: "GET"},
				{Object: "/admin/points/backfill/preview", Action: "POST"},
				{Object: "/admin/points/backfill", Action: "POST"},
				{Object: "/admin/lotteries", Action: "*"},
				{Object: "/admin/lotteries/:id", Action: "*"},
				{Object: "/admin/lotteries/:id/prizes/:prize_id/codes/import", Action: "POST"},
				{Object: "/admin/lotteries/:id/prizes/:prize_id/codes", Action: "GET"},
				{Object: "/admin/lotteries/:id/prizes/:prize_id/codes/:code_id", Action: "DELETE"},
				{Object: "/admin/lotteries/:id/grants", Action: "POST"},
				{Object: "/admin/lotteries/:id/records", Action: "GET"},
				{Object: "/admin/card-secrets", Action: "*"},
				{Object: "/admin/card-secrets/:id", Action: "*"},
				{Object: "/admin/card-secrets/batch", Action: "POST"},
				{Object: "/admin/card-secrets/import", Action: "POST"},
				{Object: "/admin/card-secrets/batch-status", Action: "PATCH"},
				{Object: "/admin/card-secrets/batch-delete", Action: "POST"},
				{Object: "/admin/card-secrets/export", Action: "POST"},
				{Object: "/admin/card-secrets/export-available", Action: "POST"},
				{Object: "/admin/card-secrets/stats", Action: "GET"},
				{Object: "/admin/card-secrets/batches", Action: "GET"},
				{Object: "/admin/card-secrets/template", Action: "GET"},
				{Object: "/admin/gift-cards", Action: "*"},
				{Object: "/admin/gift-cards/:id", Action: "*"},
				{Object: "/admin/gift-cards/generate", Action: "POST"},
				{Object: "/admin/gift-cards/batch-status", Action: "PATCH"},
				{Object: "/admin/gift-cards/export", Action: "POST"},
				{Object: "/admin/invite-codes", Action: "GET"},
				{Object: "/admin/invite-codes/generate", Action: "POST"},
				{Object: "/admin/invite-codes/:id", Action: "*"},
				{Object: "/admin/invite-codes/:id/users", Action: "GET"},
				{Object: "/admin/upload", Action: "POST"},
				{Object: "/admin/media/batch-delete", Action: "POST"},
				{Object: "/admin/media/:id", Action: "PUT"},
				{Object: "/admin/media/:id", Action: "DELETE"},
				{Object: "/admin/media", Action: "GET"},
				{Object: "/admin/affiliates/users", Action: "GET"},
				{Object: "/admin/affiliates/users/:id/status", Action: "PATCH"},
				{Object: "/admin/affiliates/users/batch-status", Action: "PATCH"},
				// 会员等级管理
				{Object: "/admin/member-levels", Action: "*"},
				{Object: "/admin/member-levels/:id", Action: "*"},
				{Object: "/admin/member-levels/backfill", Action: "POST"},
				{Object: "/admin/member-level-prices", Action: "*"},
				{Object: "/admin/member-level-prices/batch", Action: "POST"},
				{Object: "/admin/member-level-prices/:id", Action: "DELETE"},
				{Object: "/admin/member-user-prices", Action: "GET"},
				{Object: "/admin/member-user-prices/batch", Action: "POST"},
				{Object: "/admin/member-user-prices/:id", Action: "DELETE"},
				// 企业会员认证与专享权益管理
				{Object: "/admin/enterprises", Action: "*"},
				{Object: "/admin/enterprises/:id", Action: "*"},
				{Object: "/admin/enterprises/:id/domains", Action: "*"},
				{Object: "/admin/enterprises/:id/domains/batch", Action: "POST"},
				{Object: "/admin/enterprises/:id/domains/:domain_id", Action: "*"},
				{Object: "/admin/enterprises/:id/prices", Action: "GET"},
				{Object: "/admin/enterprises/:id/prices/batch", Action: "POST"},
				{Object: "/admin/enterprises/:id/prices/:price_id", Action: "DELETE"},
				{Object: "/admin/enterprises/:id/coupon-rules", Action: "*"},
				{Object: "/admin/enterprises/:id/coupon-rules/:rule_id", Action: "*"},
				{Object: "/admin/enterprises/:id/coupon-rules/grant-now", Action: "POST"},
				{Object: "/admin/enterprise-coupon-grants", Action: "GET"},
				{Object: "/admin/enterprise-domain-requests", Action: "GET"},
				{Object: "/admin/enterprise-domain-requests/:domain", Action: "DELETE"},
				{Object: "/admin/users", Action: "GET"}, // 用户专属价页面要先搜索用户
				{Object: "/admin/post-categories", Action: "GET"},
				{Object: "/admin/post-categories", Action: "POST"},
				{Object: "/admin/post-categories/:id", Action: "PUT"},
				{Object: "/admin/post-categories/:id", Action: "DELETE"},
				{Object: "/admin/post-categories/:id/status", Action: "PATCH"},
			},
			Immutable: true,
		},
		{
			Role:     "support",
			Inherits: []string{"readonly_auditor"},
			Policies: []Policy{
				{Object: "/admin/group-buys/groups", Action: "GET"},
				{Object: "/admin/group-buys/groups/:id", Action: "GET"},
				{Object: "/admin/group-buys/reactivations", Action: "GET"},
				{Object: "/admin/group-buys/reactivations", Action: "POST"},
				{Object: "/admin/group-buys/cases", Action: "POST"},
				{Object: "/admin/tickets", Action: "GET"},
				{Object: "/admin/reviews", Action: "GET"},
				{Object: "/admin/review-stats", Action: "GET"},
				{Object: "/admin/reviews/:id/moderate", Action: "POST"},
				{Object: "/admin/reviews/:id/reply", Action: "POST"},
				{Object: "/admin/ticket-statistics", Action: "GET"},
				{Object: "/admin/tickets/:id/attachments/:attachment_id", Action: "GET"},
				{Object: "/admin/tickets/:id", Action: "GET"},
				{Object: "/admin/tickets/:id/messages", Action: "GET"},
				{Object: "/admin/tickets/:id/messages", Action: "POST"},
				{Object: "/admin/tickets/:id/claim", Action: "POST"},
				{Object: "/admin/tickets/:id/assign", Action: "POST"},
				{Object: "/admin/tickets/:id/priority", Action: "POST"},
				{Object: "/admin/tickets/:id/notes", Action: "POST"},
				{Object: "/admin/tickets/:id/read", Action: "POST"},
				{Object: "/admin/tickets/:id/close", Action: "POST"},
				{Object: "/admin/tickets/:id/retry", Action: "POST"},
				{Object: "/admin/orders", Action: "GET"},
				{Object: "/admin/orders/:id", Action: "GET"},
				{Object: "/admin/orders/:id/fulfillment/download", Action: "GET"},
				{Object: "/admin/orders/:id/direct-complete", Action: "POST"},
				{Object: "/admin/orders/:id/direct-release", Action: "POST"},
				{Object: "/admin/orders/:id/direct-reconcile", Action: "POST"},
				{Object: "/admin/orders/:id/direct-confirm-upstream", Action: "POST"},
				{Object: "/admin/orders/:id/direct-refund-to-wallet", Action: "POST"},
				{Object: "/admin/orders/:id/direct-manual-refund", Action: "POST"},
				{Object: "/admin/orders/invoice-titles", Action: "GET"},
				{Object: "/admin/orders/:id/invoice-file", Action: "GET"},
				{Object: "/admin/sms-verify/orders", Action: "GET"},
				{Object: "/admin/order-delivery/:order_no", Action: "GET"},
				{Object: "/admin/order-delivery/:order_no/fulfillment/download", Action: "GET"},
				{Object: "/admin/order-delivery/:order_no/direct-status", Action: "GET"},
				{Object: "/admin/order-delivery/:order_no/direct-authorize", Action: "POST"},
				{Object: "/admin/order-delivery/:order_no/hosted-recharge/status", Action: "GET"},
				{Object: "/admin/order-delivery/:order_no/hosted-recharge/entry", Action: "POST"},
				{Object: "/admin/order-delivery/:order_no/hosted-recharge/submit", Action: "POST"},
				{Object: "/admin/self-refunds", Action: "GET"},
				{Object: "/admin/order-refunds", Action: "GET"},
				{Object: "/admin/order-refunds/:id", Action: "GET"},
				{Object: "/admin/fulfillments", Action: "POST"},
				{Object: "/admin/users", Action: "GET"},
				{Object: "/admin/users/:id", Action: "GET"},
				{Object: "/admin/users/:id/storefront-session", Action: "POST"},
				{Object: "/admin/users/:id", Action: "PUT"},
				{Object: "/admin/users/batch-status", Action: "PUT"},
				{Object: "/admin/users/:id/coupon-usages", Action: "GET"},
				{Object: "/admin/users/:id/wallet", Action: "GET"},
				{Object: "/admin/users/:id/wallet/transactions", Action: "GET"},
				{Object: "/admin/users/:id/member-level", Action: "PUT"},
				{Object: "/admin/vcards/accounts", Action: "GET"},
				{Object: "/admin/vcards/cards", Action: "GET"},
				{Object: "/admin/vcards/cards/:id/review", Action: "POST"},
				{Object: "/admin/vcards/accounts/:id/approve", Action: "POST"},
				{Object: "/admin/vcards/accounts/:id/reject", Action: "POST"},
				{Object: "/admin/vcards/accounts/:id/quota", Action: "POST"},
				{Object: "/admin/users/:id/enterprise", Action: "GET"},
				{Object: "/admin/enterprise-verifications", Action: "GET"},
				{Object: "/admin/enterprise-verifications/:id/revoke", Action: "POST"},
				{Object: "/admin/enterprise-coupon-grants", Action: "GET"},
				{Object: "/admin/users/:id/oauth/telegram", Action: "DELETE"},
				{Object: "/admin/users/:id/oauth/google", Action: "DELETE"},
				{Object: "/admin/users/:id/2fa", Action: "DELETE"}, // 客服协助用户重置丢失 TOTP+恢复码 的 2FA
				{Object: "/admin/user-login-logs", Action: "GET"},
				{Object: "/admin/wallet/recharges", Action: "GET"},
				{Object: "/admin/wallet/recharges/:id", Action: "GET"},
				{Object: "/admin/wallet/recharges/:id/manual-confirm-payment", Action: "POST"},
				{Object: "/admin/payments", Action: "GET"},
				{Object: "/admin/payments/:id", Action: "GET"},
				{Object: "/admin/gift-cards", Action: "GET"},
			},
			Immutable: true,
		},
		{
			Role:     "integration",
			Inherits: []string{"readonly_auditor"},
			Policies: []Policy{
				{Object: "/admin/vcards/products", Action: "GET"},
				{Object: "/admin/vcards/products/sync", Action: "POST"},
				{Object: "/admin/site-connections", Action: "*"},
				{Object: "/admin/site-connections/:id", Action: "*"},
				{Object: "/admin/site-connections/:id/ping", Action: "POST"},
				{Object: "/admin/site-connections/:id/status", Action: "PUT"},
				{Object: "/admin/site-connections/:id/reapply-markup", Action: "POST"},
				{Object: "/admin/sms-verify/config", Action: "GET"},
				{Object: "/admin/sms-verify/config", Action: "PUT"},
				{Object: "/admin/sms-verify/test", Action: "POST"},
				{Object: "/admin/sms-verify/catalog/sync", Action: "POST"},
				{Object: "/admin/sms-verify/catalog", Action: "GET"},
				{Object: "/admin/product-mappings", Action: "*"},
				{Object: "/admin/product-mappings/:id", Action: "*"},
				{Object: "/admin/product-mappings/:id/sync", Action: "POST"},
				{Object: "/admin/product-mappings/:id/status", Action: "PUT"},
				{Object: "/admin/product-mappings/import", Action: "POST"},
				{Object: "/admin/product-mappings/batch-import", Action: "POST"},
				{Object: "/admin/product-mappings/batch-sync", Action: "POST"},
				{Object: "/admin/product-mappings/batch-status", Action: "POST"},
				{Object: "/admin/product-mappings/batch-delete", Action: "POST"},
				{Object: "/admin/procurement-orders", Action: "GET"},
				{Object: "/admin/procurement-orders/stats", Action: "GET"},
				{Object: "/admin/procurement-orders/:id", Action: "GET"},
				{Object: "/admin/procurement-orders/:id/upstream-payload/download", Action: "GET"},
				{Object: "/admin/procurement-orders/:id/retry", Action: "POST"},
				{Object: "/admin/procurement-orders/:id/cancel", Action: "POST"},
				{Object: "/admin/reconciliation/run", Action: "POST"},
				{Object: "/admin/reconciliation/jobs", Action: "GET"},
				{Object: "/admin/reconciliation/jobs/:id", Action: "GET"},
				{Object: "/admin/reconciliation/items/:id/resolve", Action: "PUT"},
				{Object: "/admin/api-credentials", Action: "*"},
				{Object: "/admin/api-credentials/:id", Action: "*"},
				{Object: "/admin/api-credentials/:id/approve", Action: "POST"},
				{Object: "/admin/api-credentials/:id/reject", Action: "POST"},
				{Object: "/admin/api-credentials/:id/status", Action: "PUT"},
				{Object: "/admin/upstream-products", Action: "GET"},
				{Object: "/admin/upstream-categories", Action: "GET"},
				{Object: "/admin/upstream-category-counts", Action: "GET"},
				{Object: "/admin/resellers/operations/overview", Action: "GET"},
				{Object: "/admin/resellers/profiles", Action: "GET"},
				{Object: "/admin/resellers/profiles/:id", Action: "GET"},
				{Object: "/admin/resellers/profiles/:id", Action: "PUT"},
				{Object: "/admin/resellers/profiles/:id/system-domain", Action: "PUT"},
				{Object: "/admin/resellers/profiles/:id/approve", Action: "POST"},
				{Object: "/admin/resellers/profiles/:id/reject", Action: "POST"},
				{Object: "/admin/resellers/domains", Action: "GET"},
				{Object: "/admin/resellers/domains/:id/approve", Action: "POST"},
				{Object: "/admin/resellers/domains/:id/set-primary", Action: "POST"},
				{Object: "/admin/resellers/site-configs", Action: "GET"},
				{Object: "/admin/resellers/site-configs/:reseller_id", Action: "GET"},
				{Object: "/admin/resellers/site-configs/:reseller_id", Action: "PUT"},
				{Object: "/admin/resellers/site-configs/:reseller_id/reset", Action: "POST"},
				{Object: "/admin/resellers/product-settings", Action: "GET"},
				{Object: "/admin/resellers/product-settings/:reseller_id/:product_id", Action: "GET"},
				{Object: "/admin/resellers/product-settings/:reseller_id/:product_id/preview", Action: "POST"},
				{Object: "/admin/resellers/product-settings/:reseller_id/:product_id", Action: "PUT"},
				{Object: "/admin/resellers/product-settings/:reseller_id/:product_id", Action: "DELETE"},
			},
			Immutable: true,
		},
		{
			Role:     "finance",
			Inherits: []string{"readonly_auditor"},
			Policies: []Policy{
				{Object: "/admin/group-buys/campaigns", Action: "GET"},
				{Object: "/admin/group-buys/campaigns/:id", Action: "GET"},
				{Object: "/admin/group-buys/campaigns/:id/metrics", Action: "GET"},
				{Object: "/admin/group-buys/campaigns/:id/preview", Action: "POST"},
				{Object: "/admin/group-buys/approvals/:id/decide", Action: "POST"},
				{Object: "/admin/group-buys/groups", Action: "GET"},
				{Object: "/admin/group-buys/groups/:id", Action: "GET"},
				{Object: "/admin/group-buys/cases/:id/resolve", Action: "POST"},
				{Object: "/admin/group-buys/reconciliation", Action: "GET"},
				{Object: "/admin/group-buys/export", Action: "GET"},
				{Object: "/admin/group-buys/retries", Action: "POST"},
				{Object: "/admin/group-buys/audit", Action: "GET"},
				{Object: "/admin/vcards/accounts", Action: "GET"},
				{Object: "/admin/vcards/accounts/:id/release", Action: "POST"},
				{Object: "/admin/vcards/operations", Action: "GET"},
				{Object: "/admin/payments", Action: "GET"},
				{Object: "/admin/payments/:id", Action: "GET"},
				{Object: "/admin/payments/export", Action: "GET"},
				{Object: "/admin/payment-channels", Action: "*"},
				{Object: "/admin/payment-channels/:id", Action: "*"},
				{Object: "/admin/payment-channels/:id/wechatpay-public-key-test", Action: "POST"},
				{Object: "/admin/orders", Action: "GET"},
				{Object: "/admin/orders/:id", Action: "GET"},
				{Object: "/admin/orders/:id", Action: "PATCH"},
				{Object: "/admin/orders/:id/invoice-status", Action: "PATCH"},
				{Object: "/admin/orders/:id/invoice-info", Action: "PATCH"},
				{Object: "/admin/orders/:id/invoice-reissue", Action: "PATCH"},
				{Object: "/admin/orders/invoice-titles", Action: "GET"},
				{Object: "/admin/orders/:id/invoice-file", Action: "POST"},
				{Object: "/admin/orders/:id/invoice-file", Action: "GET"},
				{Object: "/admin/orders/:id/invoice-send-email", Action: "POST"},
				{Object: "/admin/sms-verify/orders/:id/refund", Action: "POST"},
				{Object: "/admin/orders/:id/refund-to-wallet", Action: "POST"},
				{Object: "/admin/orders/:id/manual-refund", Action: "POST"},
				{Object: "/admin/orders/:id/manual-confirm-payment", Action: "POST"},
				{Object: "/admin/order-refunds", Action: "GET"},
				{Object: "/admin/order-refunds/:id", Action: "GET"},
				{Object: "/admin/order-refunds/:id/payment-fee", Action: "PATCH"},
				{Object: "/admin/self-refunds", Action: "GET"},
				{Object: "/admin/self-refunds/:id", Action: "POST"},
				{Object: "/admin/settings/self-refunds", Action: "GET"},
				{Object: "/admin/settings/self-refunds", Action: "PUT"},
				{Object: "/admin/affiliates/commissions", Action: "GET"},
				{Object: "/admin/affiliates/withdraws", Action: "GET"},
				{Object: "/admin/affiliates/withdraws/:id/reject", Action: "POST"},
				{Object: "/admin/affiliates/withdraws/:id/pay", Action: "POST"},
				{Object: "/admin/resellers/operations/finance", Action: "GET"},
				{Object: "/admin/resellers/ledger-entries", Action: "GET"},
				{Object: "/admin/resellers/balance-accounts", Action: "GET"},
				{Object: "/admin/resellers/withdraws", Action: "GET"},
				{Object: "/admin/resellers/withdraws/:id/reject", Action: "POST"},
				{Object: "/admin/resellers/withdraws/:id/pay", Action: "POST"},
				{Object: "/admin/gift-cards", Action: "GET"},
				{Object: "/admin/gift-cards/export", Action: "POST"},
				{Object: "/admin/wallet/recharges", Action: "GET"},
				{Object: "/admin/wallet/recharges/:id", Action: "GET"},
				{Object: "/admin/wallet/recharges/:id/manual-confirm-payment", Action: "POST"},
				{Object: "/admin/wallet/recharges/:id/manual-refund", Action: "POST"},
				{Object: "/admin/users/:id/wallet", Action: "GET"},
				{Object: "/admin/users/:id/wallet/transactions", Action: "GET"},
				{Object: "/admin/users/:id/wallet/adjust", Action: "POST"},
			},
			Immutable: true,
		},
		{
			Role:     "system_admin",
			Inherits: []string{"readonly_auditor"},
			Policies: []Policy{
				{Object: "/admin/group-buys/controls", Action: "GET"},
				{Object: "/admin/group-buys/controls", Action: "PUT"},
				{Object: "/admin/group-buys/audit", Action: "GET"},
				{Object: "/admin/settings/tickets", Action: "GET"},
				{Object: "/admin/settings/tickets", Action: "PUT"},
				{Object: "/admin/settings/reviews", Action: "GET"},
				{Object: "/admin/settings/reviews", Action: "PUT"},
				// 系统设置
				{Object: "/admin/settings", Action: "*"},
				{Object: "/admin/settings/smtp", Action: "*"},
				{Object: "/admin/settings/smtp/test", Action: "POST"},
				{Object: "/admin/settings/captcha", Action: "*"},
				{Object: "/admin/settings/telegram-auth", Action: "*"},
				{Object: "/admin/settings/google-auth", Action: "*"},
				{Object: "/admin/users/:id/oauth/google", Action: "DELETE"},
				{Object: "/admin/settings/notification-center", Action: "*"},
				{Object: "/admin/settings/notification-center/logs", Action: "GET"},
				{Object: "/admin/settings/notification-center/test", Action: "POST"},
				{Object: "/admin/settings/notifications", Action: "*"},
				{Object: "/admin/settings/notifications/logs", Action: "GET"},
				{Object: "/admin/settings/notifications/test", Action: "POST"},
				{Object: "/admin/settings/order-email-template", Action: "*"},
				{Object: "/admin/settings/order-email-template/reset", Action: "POST"},
				{Object: "/admin/settings/invoice-lookup", Action: "*"},
				{Object: "/admin/settings/invoice-lookup/test", Action: "POST"},
				{Object: "/admin/settings/affiliate", Action: "*"},
				{Object: "/admin/settings/affiliate/rebate-bar", Action: "GET"},
				{Object: "/admin/settings/affiliate/rebate-bar", Action: "PUT"},
				{Object: "/admin/settings/telegram-bot", Action: "*"},
				{Object: "/admin/settings/telegram-bot/runtime-status", Action: "GET"},
				{Object: "/admin/settings/telegram-assistant", Action: "GET"},
				{Object: "/admin/settings/telegram-assistant", Action: "PUT"},
				{Object: "/admin/settings/telegram-assistant/test", Action: "POST"},
				{Object: "/admin/settings/telegram-assistant/staff", Action: "GET"},
				{Object: "/admin/settings/telegram-assistant/staff/:id", Action: "DELETE"},
				{Object: "/admin/vcards/settings", Action: "GET"},
				{Object: "/admin/vcards/settings", Action: "PUT"},
				{Object: "/admin/vcards/audit", Action: "GET"},
				{Object: "/admin/enterprise-settings", Action: "*"},
				// 权限管理（仅 system_admin 可操作）
				{Object: "/admin/authz/me", Action: "GET"},
				{Object: "/admin/authz/roles", Action: "*"},
				{Object: "/admin/authz/roles/:role", Action: "*"},
				{Object: "/admin/authz/roles/:role/policies", Action: "GET"},
				{Object: "/admin/authz/admins", Action: "*"},
				{Object: "/admin/authz/admins/:id", Action: "*"},
				{Object: "/admin/authz/admins/:id/roles", Action: "*"},
				{Object: "/admin/authz/admins/:id/api-tokens", Action: "GET"},
				{Object: "/admin/authz/admins/:id/api-tokens", Action: "POST"},
				{Object: "/admin/authz/admins/:id/api-tokens/:token_id", Action: "DELETE"},
				{Object: "/admin/authz/admins/:id/api-tokens/:token_id/rotate", Action: "POST"},
				{Object: "/admin/authz/admins/:id/2fa/reset", Action: "POST"}, // 超管重置目标管理员 2FA（handler 仍二次校验 isSuper）
				{Object: "/admin/authz/policies", Action: "*"},
				{Object: "/admin/authz/permissions/catalog", Action: "GET"},
				{Object: "/admin/authz/audit-logs", Action: "GET"},
				// 系统信息与版本检测
				{Object: "/admin/system/version/check", Action: "GET"},
				// 一键升级（下载替换二进制 / 回滚 / 重启进程）
				{Object: "/admin/system/update/capability", Action: "GET"},
				{Object: "/admin/system/update/status", Action: "GET"},
				{Object: "/admin/system/update/start", Action: "POST"},
				{Object: "/admin/system/update/rollback", Action: "POST"},
				{Object: "/admin/system/restart", Action: "POST"},
				// 渠道客户端管理
				{Object: "/admin/channel-clients", Action: "*"},
				{Object: "/admin/channel-clients/:id", Action: "*"},
				{Object: "/admin/channel-clients/:id/status", Action: "PUT"},
				{Object: "/admin/channel-clients/:id/reset-secret", Action: "POST"},
				// Telegram Bot 群发
				{Object: "/admin/telegram-bot/broadcasts", Action: "*"},
				{Object: "/admin/telegram-bot/broadcasts/:id", Action: "GET"},
				{Object: "/admin/telegram-bot/broadcasts/:id", Action: "DELETE"},
				{Object: "/admin/telegram-bot/users", Action: "GET"},
				// 合规声明
				{Object: "/admin/compliance/acknowledge", Action: "POST"},
				{Object: "/admin/resellers/profiles/:id/disable", Action: "POST"},
				{Object: "/admin/resellers/profiles/:id/restore", Action: "POST"},
				{Object: "/admin/resellers/domains/:id/disable", Action: "POST"},
			},
			Immutable: true,
		},
	}

	seedIndex := make(map[string]int, len(seeds))
	for i := range seeds {
		seedIndex[seeds[i].Role] = i
	}
	for _, plugin := range directfulfillment.All() {
		for _, rule := range plugin.RBACRules() {
			if idx, ok := seedIndex[rule.Role]; ok {
				seeds[idx].Policies = append(seeds[idx].Policies, Policy{
					Object: rule.Object,
					Action: rule.Action,
				})
			}
		}
	}
	return seeds
}

// BootstrapBuiltinRoles 初始化预置角色与默认策略
func (s *Service) BootstrapBuiltinRoles() error {
	if s == nil || s.enforcer == nil {
		return fmt.Errorf("authz service unavailable")
	}

	changed := false
	for _, seed := range BuiltinRoleSeeds() {
		role, err := NormalizeRole(seed.Role)
		if err != nil {
			return err
		}

		exists, err := s.enforcer.HasNamedGroupingPolicy("g", role, roleAnchor)
		if err != nil {
			return fmt.Errorf("check builtin role failed: %w", err)
		}
		if !exists {
			added, err := s.enforcer.AddNamedGroupingPolicy("g", role, roleAnchor)
			if err != nil {
				return fmt.Errorf("create builtin role failed: %w", err)
			}
			if added {
				changed = true
			}
		}

		desiredParents := map[string]struct{}{roleAnchor: {}}
		for _, parent := range seed.Inherits {
			parentRole, err := NormalizeRole(parent)
			if err != nil {
				return err
			}
			desiredParents[parentRole] = struct{}{}
			added, err := s.enforcer.AddNamedGroupingPolicy("g", role, parentRole)
			if err != nil {
				return fmt.Errorf("link role inheritance failed: %w", err)
			}
			if added {
				changed = true
			}
		}
		if seed.Immutable {
			currentLinks, err := s.enforcer.GetFilteredNamedGroupingPolicy("g", 0, role)
			if err != nil {
				return fmt.Errorf("list builtin role links failed: %w", err)
			}
			for _, link := range currentLinks {
				if len(link) < 2 {
					continue
				}
				if _, keep := desiredParents[link[1]]; keep {
					continue
				}
				removed, err := s.enforcer.RemoveNamedGroupingPolicy("g", link)
				if err != nil {
					return fmt.Errorf("remove stale builtin role link failed: %w", err)
				}
				if removed {
					changed = true
				}
			}
		}

		desiredPolicies := make(map[string]struct{}, len(seed.Policies))
		for _, policy := range seed.Policies {
			action := NormalizeAction(policy.Action)
			if action == "" {
				return fmt.Errorf("builtin policy action is required")
			}
			object := NormalizeObject(policy.Object)
			desiredPolicies[object+"|"+action] = struct{}{}
			added, err := s.enforcer.AddPolicy(role, object, action)
			if err != nil {
				return fmt.Errorf("add builtin policy failed: %w", err)
			}
			if added {
				changed = true
			}
		}
		if seed.Immutable {
			currentPolicies, err := s.enforcer.GetFilteredPolicy(0, role)
			if err != nil {
				return fmt.Errorf("list builtin role policies failed: %w", err)
			}
			for _, policy := range currentPolicies {
				if len(policy) < 3 {
					continue
				}
				object := NormalizeObject(policy[1])
				action := NormalizeAction(policy[2])
				if _, keep := desiredPolicies[object+"|"+action]; keep {
					continue
				}
				removed, err := s.enforcer.RemovePolicy(role, object, action)
				if err != nil {
					return fmt.Errorf("remove stale builtin role policy failed: %w", err)
				}
				if removed {
					changed = true
				}
			}
		}
	}

	if changed {
		return s.saveAndReload()
	}
	return nil
}
