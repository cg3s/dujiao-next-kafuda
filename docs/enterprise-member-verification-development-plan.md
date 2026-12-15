# 会员企业认证与企业专享权益开发计划

| 项目 | 内容 |
| --- | --- |
| 更新日期 | 2026-12-15 |
| 需求校准 | 后台可持续维护企业档案与企业邮箱域名库；登录会员绑定企业邮箱并通过验证码自动审核（严格隐私隔离，零关联其他企业用户隐私）；按企业配置专享折扣/自带活动价与每月自动赠送专属优惠券 |
| 整体状态 | 规划完成，待确认第 8 节业务细节后按 E01–E10 分阶段实施 |
| 原始依据 | 当前仓库 `users`、`email_verify_codes`、`member_levels`、`user_product_prices`、`promotions`、`coupons`、`asynq` 任务调度及前台个人中心/计价调用链 |
| 仓库约束 | [AGENTS.md](../AGENTS.md)、[README.md](../README.md) |

> 本方案严格遵守仓库模块化单体分层（`internal/architecture/`）、SQLite/PostgreSQL 双库事务安全（严禁在事务内调用 SMTP 或触碰全局 DB）、后台 Casbin RBAC 覆盖（`internal/authz/bootstrap.go`）及三语国际化规范。

---

## 1. 业务目标与核心原则

### 1.1 完整业务闭环
1. **后台持续运营企业库与域名库**：管理员可在后台不断新增、编辑、启停企业信息（多语言名称、Logo、徽章文案、备注）并维护该企业名下的**一个或多个企业邮箱域名**（支持批量导入与精确/子域匹配），并内置公共免费邮箱域名黑名单拦截误录。
2. **极简认证 + 自动审核**：已登录会员进入「个人中心 → 企业认证」，仅需输入自己的企业邮箱并接收 6 位邮箱验证码，平台校验验证码正确且域名命中启用中企业后，**立即自动审核通过**并授予该企业专属权益。
3. **严格隐私隔离（铁律）**：
   - **最小化采集**：仅认证企业邮箱本身，不收集真实姓名、工号、部门、手机号、身份证、在职证明等任何额外个人信息；
   - **零横向关联**：同企业已认证用户之间**完全隔离**，不建立企业通讯录、不暴露同企业其他成员列表/邮箱/订单/消费记录/人数，也不提供匿名域名枚举探测接口；
   - **独立于登录邮箱**：企业邮箱仅用于企业身份认证与权益归属，**不修改用户原有的平台登录邮箱**（`users.email`），支持个人邮箱/Telegram/Google 登录用户无感绑定企业邮箱。
4. **按企业定制专享折扣（自带活动价）**：每家企业可独立配置**企业全局折扣率**（如全场 95 折）及**商品/SKU 级专属活动价**（支持一口价特价或百分比折扣，含可选生效时段），认证会员浏览商品与结算时自动生效。
5. **按企业配置每月赠送优惠券**：每家企业可配置一条或多条月度赠券模板，系统在**首次认证通过当月立即补发**并在**每月固定日期定时自动发放**个人专属优惠券到会员账户，结算页支持一键点选使用，无需手工抄码。

---

## 2. 隐私隔离与防滥用安全设计

| 风险点 | 防护设计 |
| --- | --- |
| **关联同企业其他成员隐私** | 业务层与数据库不建“企业团队/同事视图”；前台所有接口仅返回**当前登录用户本人**的认证状态、企业展示名/Logo 与脱敏企业邮箱（如 `a***@corp.com`）；后台认证台账默认聚焦聚合统计，不向前台暴露任何企业域名清单或成员数。 |
| **公共免费邮箱误入企业库** | 后台新增/导入企业域名时强制校验内置公共邮箱黑名单（`gmail.com`、`qq.com`、`163.com`、`126.com`、`outlook.com`、`hotmail.com`、`icloud.com`、`yahoo.com`、`foxmail.com`、`sina.com`、`proton.me` 等，后台支持追加黑名单），禁止误录导致全网白嫖。 |
| **同一员工邮箱给多个小号领券/拿折扣** | 对企业邮箱做规范化处理 `canonical_work_email`（小写、去除首尾空格、去除 `+alias` 标签如 `alice+1@corp.com -> alice@corp.com`），计算 `canonical_work_email_hash`（SHA-256）加唯一约束：**同一有效企业邮箱同时只能绑定 1 个平台会员账号**。 |
| **解绑换小号重复撸“每月赠送优惠券”** | 月度发券台账 `enterprise_coupon_grants` 同时建立 `(rule_id, grant_month, canonical_work_email_hash, seq)` 与 `(rule_id, grant_month, user_id, seq)` 双唯一索引——即使同月解绑换绑新账号，**同一个企业邮箱当月绝不重复发券**；且增加换绑/解绑冷却期（默认 30 天可配）。 |
| **专属优惠券被转发给非企业用户使用** | 扩展 `coupons` 支持 `owner_user_id`（个人专属券），在 `couponapp.Service.ApplyCoupon` 强制校验 `!isGuest && userID == coupon.OwnerUserID`，他人即便拿到优惠码也无法核销。 |
| **验证码轰炸与域名枚举探测** | 新增受鉴权专用用途 `VerifyPurposeEnterpriseBind = "enterprise_bind"`（**不放开**给未登录公开 `/auth/send-verify-code` 入口）；强制登录态 + Redis 按 `UserID+IP` 限流 + 同邮箱 60s 发送间隔 + 验证码 10 分钟过期/最多 5 次试错；未命中企业域名时不发信。 |
| **员工离职后长期滞留企业折扣** | 支持在企业或全局层配置可选的**周期复验天数** `reverify_interval_days`（默认 `0` = 长期有效；可设为 `180`/`365` 天）：到期前站内与邮件提醒向原企业邮箱重发一次验证码续期，逾期未复验自动转为 `expired` 并暂停企业折扣与月度发券。 |

---

## 3. 核心业务与计价/发券机制设计

### 3.1 企业邮箱自动审核流程

```mermaid
sequenceDiagram
    actor User as 已登录会员
    participant API as enterprise UserHandler
    participant DB as 本地DB
    participant SMTP as 现有 SMTP 发信服务
    participant Coupon as 月度发券服务

    User->>API: POST /api/v1/enterprise/verify/send-code (work_email)
    API->>DB: 规范化邮箱与域名 -> 校验域名命中启用中企业 + 邮箱未被其他账号占用
    alt 域名未收录
        API->>DB: 仅累加未收录域名需求计数(不记邮箱前缀与用户ID)
        API-->>User: 提示暂不支持该企业邮箱域名，可联系客服申请收录
    else 命中企业且通过频控
        API->>DB: 写入 email_verify_codes (purpose=enterprise_bind, user_id, work_email)
        Note over API,SMTP: 事务外发信，遵守 SQLite 规范
        API->>SMTP: SendVerifyCode(work_email, 6位码, enterprise_bind, locale)
        SMTP-->>User: 发送企业认证验证码邮件
        API-->>User: 验证码已发送
    end

    User->>API: POST /api/v1/enterprise/verify/confirm (work_email, code)
    API->>DB: 短事务: 校验并核销验证码 + 复核域名与邮箱唯一性 + 写 user_enterprise_verifications(verified)
    DB-->>API: 自动审核通过
    API->>Coupon: 幂等触发当月首张企业优惠券补发(按 rule+month+email_hash 去重)
    API-->>User: 返回已认证企业名称、徽章与本月获赠优惠券
```

### 3.2 企业专享折扣（自带活动价）与现有定价体系的融合

当前仓库在 [order_service_validate.go](../internal/modules/order/application/order_service_validate.go) 中的真实计价链路为：
`SKU 基础价 → ① 全站活动价 / ② 批发阶梯价（取低） → ③ 会员等级价 → ④ 用户专属价（取低） → ⑤ 优惠券抵扣 → ⑥ Quefa 成本底线校验`。

接入**企业专享价**时保持**商品列表、商品详情、快速购买、订单预览、下单扣款五处完全同口径**：

1. **企业专享价优先级（单企业内）**：
   `SKU 级企业专属价（一口价或折扣率） > 商品级企业专属价（一口价或折扣率） > 企业全局默认折扣率（1~99，100=不打折）`
   - 每条商品/SKU 级企业专属价支持可选 `starts_at` / `ends_at`（可做成企业周期性自带活动价）。
2. **与全站活动价/会员等级价的关系（默认防折上折亏本）**：
   - 在企业配置 `price_stack_mode`（默认 **`best_of` 择优取低**）：
     - **`best_of`（默认推荐）**：将「普通路径算出的商品单价（全站活动价/批发价 + 会员等级价）」与「企业专享价」比较，**取更低者生效**，避免「全站 8 折 × 会员 9 折 × 企业 85 折」叠加击穿利润；
     - **`stack_after_promo`（可选）**：允许个别企业先享全站活动价再叠加企业折扣率，但仍强制受 **Quefa/直充成本底线（`CostFloor`）与价格 > 0** 硬保护。
   - **账务口径清晰**：订单、订单项与 `OrderPreview` 增加 `enterprise_id_snapshot` 与 `enterprise_discount_amount`，结算页单列一行「企业专享优惠（-¥XX）」，保持：
     $$\text{原价} - \text{活动优惠} - \text{批发优惠} - \text{会员优惠} - \text{企业专享优惠} - \text{优惠券} = \text{商品实付}$$
   - **用户专属价仍为最高特例**：若管理员针对某单人配置了更低的 `UserProductPrice` 一口价，依然按既有逻辑择优生效。
   - **分销子站隔离**：`isResellerOrderContext(tenant)` 下保持不应用主站企业折扣（与现有促销/会员/优惠券一致）。
   - **展示侧隐私安全**：[public_view.go](../internal/modules/catalog/product/transport/http/public_view.go) 仅在请求携带已登录用户 JWT 且该用户处于 `verified` 企业认证态时，计算并下发**该用户所属单家企业**的 `enterprise_price_amount` 与 `enterprise_label`；未登录游客或其他企业用户完全看不到别的企业的价格。

### 3.3 每月赠送优惠券（个人专属券 + 自动发放 + 结算一键选券）

1. **复用 `coupons` 核销主链路（不另起炉灶）**：
   - 为 `coupons` 表增加轻量个人归属字段：
     - `owner_user_id`（`uint`, `default:0`, `index`）：`0` 为现有公开码；`> 0` 为个人专属券，仅该 `user_id` 登录态可用；
     - `source_type`（`varchar(32)`, `default:'manual'`，如 `'enterprise_monthly'`）；
     - `source_enterprise_id`（`uint`, `default:0`, `index`）；
   - 同时扩展优惠券范围支持 **`ScopeType = "all"`（全场通用）** 与原有 `ScopeType = "product"`（指定商品/SKU），满足企业月度全场通用券或指定品类券两类运营需求。
2. **双保险发放机制**：
   - **认证即发**：当用户首次通过企业认证且规则开启 `grant_on_first_verify = true` 时，即时发放当月券；
   - **定时月发 + 漏发补偿**：在 [internal/app/jobs/service.go](../internal/app/jobs/service.go) 注册 `asynq.Scheduler` 周期任务（建议每小时触发一次轻扫描，按站点时区如 `Asia/Shanghai` 判断 `today >= rule.grant_day`，游标分批扫描当月尚未发放的 `verified` 有效会员），短事务逐批落库 `coupons` + `enterprise_coupon_grants`；即使服务跨月停机重启也能自动补发且绝不重发；
   - **后台一键补发**：运营新增/修改某企业赠券规则后，可在后台对已认证会员触发一次当月补发任务。
3. **前台零门槛使用**：
   - 个人中心「我的优惠券 / 企业权益」展示本月获赠的专属券（面额、门槛、适用范围、到期时间、使用状态）；
   - 结算页（[useCheckout.ts](../frontend/user/src/composables/useCheckout.ts)）在登录态下加载 `GET /api/v1/coupons/mine?status=available`，在优惠码输入框下方展示可点击的专属券卡片，**一键选中自动填入并实时预览折后价**。

---

## 4. 系统架构与仓库落点

### 4.1 后端模块目录规划（完全符合 `internal/architecture/` 分层）

```text
internal/
  modules/
    enterprise/
      domain/                      # 纯领域模型（禁止 import GORM/Gin）
        enterprise.go              # 企业档案、折扣策略、复验周期
        domain_rule.go             # 企业邮箱域名规则 + 公共邮箱黑名单校验 + 域名规范化
        price.go                   # 企业商品/SKU 级专享活动价
        coupon_rule.go             # 企业月度赠券规则与发放台账
        verification.go            # 用户企业认证记录、状态机、邮箱规范化/脱敏/哈希
        domain_request.go          # 未收录域名聚合需求计数（不含用户隐私）
      contract/                    # 模块对外端口、DTO 与错误定义
        ports.go                   # PricingLookup（供 catalog/order 读取）、Store、VerifyCodePort、CouponIssuer、Notifier
        errors.go
      application/                 # 纯业务用例（零 GORM / Gin / asynq 依赖）
        enterprise_service.go      # 企业与域名库 CRUD、批量导入、公共域名黑名单拦截
        price_service.go           # 企业专享价管理 + 单价/目录价解析（与 memberlevel 同口径）
        verification_service.go    # 发码校验、自动审核、脱敏查询、解绑/换绑冷却、到期复验扫描
        coupon_grant_service.go    # 月度赠券规则 CRUD、首次认证补发、按月幂等批量发券
      infrastructure/
        gormstore/                 # 唯一允许 import GORM 的层（兼容 SQLite & PostgreSQL）
          store.go
          migrations.go
      transport/
        http/
          user_handler.go          # /api/v1/enterprise/...
          admin_handler.go         # /api/v1/admin/enterprises/...
          routes.go
        presenter/
          enterprise.go            # 买家脱敏视图与后台管理视图
  bootstrap/
    enterprise/                    # 装配模块、桥接 emailverification / smtp / coupon / product / asynq
      module.go
      adapters.go
```

### 4.2 既有模块的最小化衔接点
1. `internal/constants/constants.go`：新增 `VerifyPurposeEnterpriseBind = "enterprise_bind"` 及 `ScopeTypeAll = "all"`（若支持全场月度券）。
2. `internal/modules/notification/infrastructure/smtp/service.go`：在 `buildVerifyCodeContent` 中为 `VerifyPurposeEnterpriseBind` 补齐三语（`zh-CN` / `zh-TW` / `en-US`）企业认证验证码邮件文案。
3. `internal/modules/coupon/`：
   - `domain/coupon.go` 增加 `OwnerUserID`、`SourceType`、`SourceEnterpriseID`；
   - `application/service.go` 在 `ApplyCoupon` 增加个人专属券归属校验（`coupon.OwnerUserID > 0` 时要求 `!isGuest && userID == coupon.OwnerUserID`）及可选 `ScopeTypeAll` 匹配；
   - 新增用户查询接口 `GET /api/v1/coupons/mine`（仅查 `owner_user_id = currentUserID`）。
4. `internal/modules/catalog/product/transport/http/public_view.go` & `internal/modules/order/application/order_service_validate.go`：
   - 通过 `enterprise/contract` 注入只读定价端口 `EnterprisePricingResolver`；
   - 在开启订单事务前读好用户企业认证快照与企业专享价簿（严守 SQLite 单写连接防死锁规则！）；
   - `orders` / `order_items` / `OrderPreview` 新增 `EnterpriseID`（快照）与 `EnterpriseDiscountAmount`。
5. `internal/app/jobs/`：新增两个轻量周期任务：
   - `enterprise:grant_monthly_coupons`（每小时幂等巡检并按站点时区发放本月到期企业券）；
   - `enterprise:expire_verifications`（每日巡检开启了周期复验的企业，发送到期提醒并将逾期未复验记录转为 `expired`）。
6. `internal/authz/bootstrap.go`：同步补齐后台 RBAC 策略并通过 `internal/app/httpserver/rbac_coverage_test.go`。

### 4.3 核心数据库表设计（兼容 SQLite & PostgreSQL）

| 表名 | 核心字段与索引 | 关键用途 |
| --- | --- | --- |
| `enterprises` | `id`, `slug`（unique）, `name_json`, `badge_text_json`, `logo_url`, `description_json`, `discount_rate`（decimal(6,2), 默认 100）, `price_stack_mode`（`best_of`/`stack_after_promo`）, `auto_approve`（bool, 默认 true）, `reverify_interval_days`（int, 默认 0）, `unbind_cooldown_days`（int, 默认 30）, `sort_order`, `is_active`, `deleted_at` | 企业档案与基础折扣策略 |
| `enterprise_domains` | `id`, `enterprise_id`（index）, `domain`（lowercase FQDN, 唯一有效索引）, `match_mode`（`exact`/`include_subdomains`）, `is_active`, `note`, `created_at` | 企业邮箱域名库（支持一企多域名不断扩充） |
| `enterprise_product_prices` | `id`, `enterprise_id`, `product_id`, `sku_id`（0=全 SKU）, `price_amount`（一口价）, `discount_rate`（折扣率 1-99，与一口价互斥）, `starts_at`, `ends_at`, `is_active`；联合唯一 `(enterprise_id, product_id, sku_id)` | 企业专属商品/SKU 活动价 |
| `enterprise_coupon_rules` | `id`, `enterprise_id`（index）, `name_json`, `type`（`fixed`/`percent`）, `value`, `min_amount`, `max_discount`, `disabled_wholesale_price`, `per_item_discount`, `scope_type`（`all`/`product`）, `scope_ref_ids`, `scope_sku_ids`, `monthly_quantity`, `grant_day`（1-28）, `validity_mode`（`month_end`/`fixed_days`）, `validity_days`, `grant_on_first_verify`, `is_active` | 每月赠送优惠券规则模板 |
| `user_enterprise_verifications` | `id`, `user_id`（唯一有效索引）, `enterprise_id`（index）, `domain_id`, `work_email_masked`（脱敏展示）, `work_email_encrypted`（AES-256-GCM 密文，用于到期复验发信，不明文裸奔）, `canonical_work_email_hash`（SHA-256, 唯一有效索引防一箱多号）, `status`（`verified`/`expired`/`unbound`/`revoked`）, `verified_at`, `expires_at`, `last_unbound_at`, `reminded_at` | 用户企业认证结果（零关联其他成员，且原邮箱密文存储） |
| `enterprise_coupon_grants` | `id`, `rule_id`, `enterprise_id`, `user_id`, `canonical_work_email_hash`, `grant_month`（`YYYY-MM`）, `seq`, `coupon_id`（关联 `coupons.id`）, `granted_at`；双唯一索引 `(rule_id, grant_month, canonical_work_email_hash, seq)` 与 `(rule_id, grant_month, user_id, seq)` | 月度发券幂等台账与防换号重复领券核心锁 |
| `enterprise_domain_requests` | `id`, `domain`（unique）, `request_count`, `last_requested_at` | 匿名统计用户尝试过但尚未收录的企业域名，便于运营持续丰富企业库（**绝不存用户 ID 与邮箱前缀**） |
| `enterprise_settings` | 存于现有 `settings` JSON（key: `enterprise_auth`） | 全局总开关、自定义额外公共邮箱黑名单域名、验证码发送限流配置、默认换绑冷却天数 |

> [!TIP]
> **为什么企业邮箱字段拆成 `work_email_masked` + `work_email_encrypted` + `canonical_work_email_hash`？**
> 这样既满足唯一性防重（靠 hash 唯一索引）和前端脱敏展示（直接读 `work_email_masked`），又能在开启周期复验时解密原邮箱发提醒信，同时数据库即便发生只读泄露也不会明文暴露大量企业员工邮箱！

---

## 5. 接口与前后台页面规划

### 5.1 前台用户端 API（全部挂在 `UserJWTAuthMiddleware` 下）
- `GET /api/v1/enterprise/me`：查询当前用户企业认证状态（未认证 / 已认证 / 已过期）、所属企业展示名/Logo/徽章、脱敏企业邮箱、企业折扣摘要、换绑冷却倒计时。
- `POST /api/v1/enterprise/verify/send-code`：提交企业邮箱发送 6 位验证码（限流 + 校验启用域名 + 防占用）。
- `POST /api/v1/enterprise/verify/confirm`：提交企业邮箱 + 验证码，校验通过即**自动审核生效**并触发当月首券发放。
- `POST /api/v1/enterprise/unbind`：用户自助解绑企业认证（受冷却期提示约束，解绑后即时停止企业折扣，但不回收已发未过期的个人券或按配置处理）。
- `GET /api/v1/coupons/mine`：分页查询当前用户的个人专属优惠券（支持按 `available` / `used` / `expired` 筛选，带所属企业标签与一键复制/适用商品摘要）。

### 5.2 后台管理端 API 与 RBAC 角色映射
- **`operations`（企业运营与权益配置）**：
  - `GET/POST /api/v1/admin/enterprises`、`GET/PUT/DELETE /api/v1/admin/enterprises/:id`、`PATCH /api/v1/admin/enterprises/:id/status`
  - `GET/POST /api/v1/admin/enterprises/:id/domains`、`POST /api/v1/admin/enterprises/:id/domains/batch`、`PUT/DELETE /api/v1/admin/enterprises/:id/domains/:domain_id`
  - `GET/PUT/DELETE /api/v1/admin/enterprises/:id/prices`（批量保存/删除商品与 SKU 专属活动价）
  - `GET/POST/PUT/DELETE /api/v1/admin/enterprises/:id/coupon-rules`、`POST /api/v1/admin/enterprises/:id/coupon-rules/:rule_id/grant-now`（手动触发当月补发）
  - `GET /api/v1/admin/enterprises/domain-requests`（查看匿名热门待收录企业域名，一键转入企业库）
- **`support`（售后与单人异常处理）**：
  - `GET /api/v1/admin/enterprises/verifications`（按 `user_id` / 企业 / 状态检索脱敏记录）
  - `POST /api/v1/admin/enterprises/verifications/:id/revoke`（吊销异常认证）
  - `GET /api/v1/admin/enterprises/coupon-grants`（查询发券与核销明细）
- **`system_admin`（全局安全设置）**：
  - `GET/PUT /api/v1/admin/enterprises/settings`（全局功能开关、公共邮箱黑名单扩充、换绑冷却天数、发码限流参数）

### 5.3 用户端页面设计方案（`frontend/user/`，三语同步、适配全部 5 套店面模板）

#### 1. 个人中心 · 企业认证与权益面板（新增路由 `/me/enterprise`）
- **文件落点**：新增 [EnterprisePanel.vue](../frontend/user/src/views/personal/EnterprisePanel.vue)，挂入 `PersonalCenter.vue` 左侧导航（图标 `Building2`，移动端自动进入顶部横向滚动标签条），并在个人中心顶部 `header` 头像旁增加已认证企业徽章展示（如 `字节跳动 · 企业会员`）。
- **三种页面状态与交互细节**：
  - **状态 A：未认证（申请验证页）**
    1. **标题栏**：复用 `PanelHeading` + 右侧徽章「自动审核 · 实时生效」。
    2. **隐私承诺提示条（强视觉露出）**：明确告知用户「仅验证企业工作邮箱，不采集姓名/工号/部门/在职证明；不关联同企业其他成员；不更改当前账号登录邮箱」。
    3. **权益预览 3 列卡**（移动端 1 列）：自带企业活动价 / 每月赠送专属券 / 本人专享随时可解绑。
    4. **极简 2 字段验证表单**：
       - **企业工作邮箱输入框 + 发送验证码按钮**（点击发码后 60 秒倒计时；发码前后端校验域名，公共个人邮箱直接提示拦截，未收录域名给出友好提示并匿名累计域名热度，绝不发信）。
       - **6 位数字验证码输入框（等宽字距）+ 提交并自动审核按钮**（错误提示剩余重试次数；校验通过无刷新无缝切换至状态 B，弹出 Toast 提示企业权益生效及本月首张专属券已到账）。
  - **状态 B：已认证（企业权益与月度券工作台）**
    1. **企业身份卡**：企业 Logo（支持 `v-adaptive-icon` 亮暗适配）+ 企业名称 + `已通过自动审核` 绿色徽章 + 脱敏企业邮箱（如 `a***@bytedance.com`）+ 认证日期/有效期 + 右上角弱化的「解除绑定」按钮（点击弹二次确认弹窗，明确说明 30 天换绑冷却期与同月不重复发券规则）。
    2. **权益概览 3 格**：企业全场专享折扣（标注择优规则）/ 企业专属活动价商品数 / 本月获赠个人专属券数。
    3. **当前生效的企业自带活动价商品区**：列出该企业专属活动价精选商品（展示企业价 + 划线原价 + 活动截止期，点击直达 `/products/:slug`）。
    4. **我的企业月度专属优惠券列表**：展示当月及有效个人专属券（面额、使用门槛、适用范围、券码、过期倒计时），提供「复制码」与「去使用」按钮；标注「仅本人账号可用，不可转赠」。
  - **状态 C：周期复验到期（`expired`）**
    - 顶部橙色提示条说明该企业开启了周期复验、当前权益暂挂，提供「向原企业邮箱重发复验验证码」一键续期或「解绑更换其他企业邮箱」。

#### 2. 商品与结算页联动改造（全 5 套模板零重复造轮子）
- **商品卡片 / 详情页 / 快速购买弹窗**：
  - 复用 [productPricing.ts](../frontend/user/src/utils/productPricing.ts) 与 `useProductDetail.ts`，当接口返回当前用户所属企业的 `enterprise_price_amount` 且低于基础价/活动价时，主价格展示企业专享价、划线原价，并在价格旁挂出企业专享胶囊徽章（如 `XX 企业专享价`）。
  - **未认证用户与游客**：接口不返回任何企业价字段，页面保持完全干净，不暴露任何合作企业价格；仅可在登录态的个人中心或商品详情页底部放一行轻量非侵入引导（后台可开关）。
- **订单结算页（[useCheckout.ts](../frontend/user/src/composables/useCheckout.ts) + 5 套 `Checkout.vue`）**：
  - 金额汇总区新增条件行：`企业专享优惠（-¥XX.XX）`（仅当 `hasPositiveAmount(previewEnterpriseDiscount)` 时渲染）。
  - 优惠券区域在原有手输优惠码输入框下方，为登录用户展示「我的可用专属券」横向可点选卡片条；点击任意券自动填入 `couponCode` 并触发 `/api/v1/orders/preview` 实时重算应付金额，再次点击可取消选中。

---

### 5.4 后台管理页面设计方案（`frontend/admin/`，基于 shadcn-vue / reka-ui，三语同步）

菜单归口在后台左侧导航 **「运营管理 → 企业认证管理」**（与「会员等级」「用户专属价」「优惠券」「活动价」同级，符合运营心智；使用 `adminUrl()` 遵循 `AGENTS.md` 动态前缀规范）：

#### 1. 主列表页：`Enterprises.vue`（路由 `/enterprises`）
- **顶部操作区**：页面标题 + 搜索框（支持按企业名或邮箱域名反查）+ 状态筛选 +「全局安全设置」按钮 + 主按钮「+ 新增企业」。
- **顶部 4 格 KPI 概览条**：已启用合作企业数 / 已收录企业域名数 / 本月发放专属券数 / 待评估未收录域名数。
- **企业管理表格**（复用现有 `Table` + `Switch` + `IdCell` 组件）：
  - 列：ID、Logo 与企业名称（多语言）、已绑定邮箱域名标签（最多展示 2 个 + `+N`）、默认全局折扣与叠加策略、专属活动价数 / 月度赠券规则数、已认证人数（仅聚合数）、启用开关、操作（「配置域名与权益」「删除」）。
- **页面底部「热门待收录企业域名（匿名统计）」卡片**：
  - 网格展示近期用户尝试认证但未命中的企业域名及累计次数（**零用户 ID、零邮箱前缀**）；每个域名卡片提供「一键收录」（点击直接拉起新增/归属域名弹窗，让运营可持续扩充企业库）。

#### 2. 企业详情 4-Tab 配置页：`EnterpriseDetail.vue`（路由 `/enterprises/:id`）
- **Tab 1：基本信息与邮箱域名库（左右 5:7 分栏）**
  - 左栏：三语名称（`zh-CN` / `zh-TW` / `en-US`）、会员徽章文案、Logo 选择（复用 `MediaPicker.vue`）、默认全局折扣率（1–100）、叠加策略单选（`best_of` 择优取低 / `stack_after_promo` 折上折）、自动审核开关、周期复验天数（0=永久）、换绑冷却天数。
  - 右栏：**企业邮箱域名管理区**：单条添加（域名 + 精确/含子域选择）+「批量粘贴导入（每行一个域名）」抽屉，提交时实时校验合法 FQDN、跨企业冲突与**公共免费邮箱黑名单拦阻**（如输入 `qq.com` / `gmail.com` 立即报红拦截）；下方列表支持单域名独立启停与删除。
- **Tab 2：专享商品 / SKU 活动价**（复用 [UserPrices.vue](../frontend/admin/src/views/admin/UserPrices.vue) 交互范式）
  - 支持选择商品与具体 SKU（或全 SKU），在「一口活动价」与「专属折扣率（1–99%）」之间**二选一互斥录入**，可选配置生效时段（`starts_at` / `ends_at`），表格实时计算并预览「原价 → 企业生效价」对比列。
- **Tab 3：每月赠送优惠券规则**
  - 规则卡片列表展示每条规则的券面类型（满减/折扣）、适用范围（全场 `all` 或指定商品/SKU）、每月发放日（1–28 号）与数量、有效期模式（自然月底 / 固定天数）、是否开启「首次认证当月补发」；
  - 顶部提供「+ 新增赠券规则」与「一键补发本月券」（仅对尚未收到当月券的已认证成员异步补发，天然幂等）。
- **Tab 4：脱敏认证台账与发券统计**（`support` / `operations` 可查）
  - 顶部展示该企业聚合统计（已认证人数、当月发券量、当月核销量）；
  - 明细表格仅展示 `User ID`、脱敏企业邮箱（`a***@corp.com`）、命中域名、状态、认证时间，支持按 `User ID` 检索并执行单人异常「吊销认证」（同时在现有 [UserDetail.vue](../frontend/admin/src/views/admin/UserDetail.vue) 侧栏补充该用户的脱敏企业认证状态与吊销按钮）。

#### 3. 全局安全与黑名单设置弹窗/子页（`system_admin`）
- 企业认证功能全局开关、默认解绑冷却天数、发码最小间隔（秒）与每小时上限、匿名未收录域名计数开关；
- **公共免费邮箱域名黑名单**：只读展示系统内置黑名单（`gmail.com`、`qq.com`、`163.com`、`outlook.com` 等）+ 多行文本框支持自定义追加拦截域名（如临时邮箱域名）。

---

## 6. 分阶段开发计划（E01–E10）

| 阶段 | 编号 | 任务名称 | 依赖 | 核心交付物与验收标准 |
| --- | --- | --- | --- | --- |
| **Phase 1<br>底座与企业库** | **E01** | `enterprise` 模块骨架、数据迁移与公共域名黑名单 | 无 | 搭建 `internal/modules/enterprise/` 分层目录与 SQLite/PostgreSQL 迁移；实现域名规范化（FQDN/小写）、`+alias` 邮箱归一与 SHA-256 哈希、AES-256-GCM 加密存储、内置公共免费邮箱黑名单及架构分层测试通过 |
| | **E02** | 后台企业信息与多域名库管理 API + RBAC | E01 | 实现企业 CRUD、多域名增删改/批量导入、未收录域名匿名计数榜、全局配置读写、Casbin RBAC 策略与 `rbac_coverage_test.go` 通过 |
| **Phase 2<br>邮箱自动审核** | **E03** | 企业邮箱验证码发送与自动审核闭环 | E01、E02 | 扩展 `VerifyPurposeEnterpriseBind` 与三语 SMTP 模板；实现登录态发码限流、6 位码核销、自动审核通过、同邮箱防多号绑定、解绑冷却与周期复验扫描任务；覆盖隐私隔离（零跨用户数据）与并发抢绑测试 |
| **Phase 3<br>企业专享价** | **E04** | 企业专享折扣/商品活动价管理与定价引擎 | E02、E03 | 实现企业全局折扣率 + 商品/SKU 级专属活动价（一口价/折扣率互斥、支持生效时段）与 `best_of` / `stack_after_promo` 解析器；覆盖与全站活动价、批发价、会员等级价、用户专属价、Quefa 成本底线组合的单测 |
| | **E05** | 目录展示价与订单结算全链路接入企业价 | E04 | 接入 `catalog/product` 公域展示（仅当前用户企业可见，零泄露其他企业价）、`order` 预览/下单快照/金额汇总与 `EnterpriseDiscountAmount` 落库；遵守事务前预读快照（防 SQLite 死锁）并跑通完整订单集成测试 |
| **Phase 4<br>每月赠券** | **E06** | 个人专属优惠券扩展与「我的优惠券」接口 | 无 | 扩展 `coupons` 支持 `owner_user_id`、`source_type`、`source_enterprise_id` 与可选 `ScopeTypeAll`；强化 `ApplyCoupon` 归属校验（防非本人盗用）；提供 `GET /api/v1/coupons/mine` 及回归测试 |
| | **E07** | 企业月度赠券规则、首次补发与定时批处理 Job | E03、E06 | 实现 `enterprise_coupon_rules` CRUD、首次认证即时发券、`asynq.Scheduler` 周期巡检按月自动发券、后台手动补发；覆盖双唯一索引防重发与解绑换号防同月双领集成测试 |
| **Phase 5<br>前后台 UI** | **E08** | 管理后台企业认证、域名库、专享价与月券页面 | E02、E04、E07 | 在 `frontend/admin/` 实现企业列表、多域名批量管理、未收录域名需求榜、商品/SKU 专属活动价、月度赠券规则及用户详情认证状态展示；三语齐备，前端单测与构建通过 |
| | **E09** | 前台个人中心企业认证、专享价展示与一键选券 | E03、E05、E06 | 在 `frontend/user/` 实现 `/me/enterprise` 企业认证面板、商品列表/详情/快购企业专享价标示、结算页企业优惠行与「我的可用专属券」一键点选；覆盖 5 套店面模板与三语校验 |
| **Phase 6<br>全量验收** | **E10** | 隐私审计、并发回归与交付验证 | E01–E09 | 全链路端到端回归（认证→自动生效专享价→首月自动发券→一键用券下单→解绑换号防复领→跨月定时发券）；验证 `gofmt`、`go vet ./...`、`go test ./...`（含架构与 RBAC 测试）、前后台 `pnpm run test && pnpm run build` 全部通过 |

---

## 7. 交付前必跑验证矩阵

- **Go 后端**：`gofmt -l` 无输出、`go vet ./...`、`go test ./...`（重点核查 `internal/architecture/...`、`internal/app/httpserver/rbac_coverage_test.go`、SQLite 与 PostgreSQL 迁移及并发用例）
- **前台用户端**：`cd frontend/user && corepack pnpm run test && corepack pnpm run build`（含三语 i18n 完整性校验与价格单测）
- **管理后台**：`cd frontend/admin && corepack pnpm run test && corepack pnpm run build`
- 验证完成后清理 `frontend/*/dist/` 构建产物。

---

## 8. 动手开发前建议确认的 4 个细节

1. **企业专享价与全站活动价的叠加规则**：默认采用 **「择优取最低（`best_of`）」**（例如全站活动 85 折、企业专享 9 折时按 85 折算；全站无活动或仅 95 折时按企业 9 折算，同时在后台单企业配置中保留「允许折上折」开关），是否符合你的预期？
2. **每月赠券的发放时间与有效期**：默认设为**首次认证当月立即补发 + 后续每月 1 号 00:05（按站点时区）自动发放**，券有效期默认**当月自然月底失效**（后台规则也支持自定义发放日与固定有效天数），是否合适？
3. **企业认证是否需要周期复验（防离职滞留）**：默认设为**认证后长期有效（`0` 天）**，同时在企业配置中预留可选复验天数（如填 `180` 或 `365` 天到期重验企业邮箱），是否需要默认开启某固定周期？
4. **未收录企业域名反馈方式**：当用户填了后台暂未录入的企业邮箱时，是否同意**仅匿名记录“该域名被请求次数”**（绝对不存用户邮箱前缀与用户 ID）到后台待收录列表，方便运营后续按热度补充企业库？
