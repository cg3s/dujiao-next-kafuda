# Kafuda 虚拟卡（买卡、充值、绑卡与防违规风控）开发计划

| 项目 | 内容 |
| --- | --- |
| 更新日期 | 2026-12-15 |
| 需求校准 | 基于 Kafuda 上游虚拟卡接口，提供先申请缴 ¥100 保证金审批 → 通过后默认限领 1 张卡（¥10 开卡 + 首充按汇率向上取整）→ 充值按汇率+费率 → 消费不计费 → 卡与平台钱包双向划转按费率收费 → 绑定服务及五层防违规风控 |
| 整体状态 | 规划完成，待确认第 8.2 节细节后从 V01 分阶段实施 |
| 原始依据 | [kafuda_api.mhtml](kafuda_api.mhtml)、[kafuda-gpt-development-plan.md](kafuda-gpt-development-plan.md) 及当前仓库模块化单体架构 |
| 仓库约束 | [AGENTS.md](../AGENTS.md)、[README.md](../README.md) |

> 本方案严格遵守仓库模块化单体分层（`internal/architecture/`）、SQLite/PostgreSQL 双库事务安全（严禁在事务内发外部 HTTP 请求）、后台 Casbin RBAC 覆盖以及前台三语白标约束（前台禁止出现上游品牌标识）。

---

## 1. 上游能力核对与关键约束（以 Kafuda 真实接口为基准）

在设计前先锚定 Kafuda 上游虚拟卡接口的**真实能力**与**硬性边界**（所有金额单位均为 **USD cents**）：

| 业务环节 | Kafuda 真实接口 | 所需 Scope | 硬性约束与风控关键点 |
| --- | --- | --- | --- |
| 卡头目录 | `GET /api/v1/card-products` | `read` | 返回 `product_code`、`network`、`issuing_area`、`open_fee_cents`、`min_amount_cents`、`max_amount_cents`、`min_recharge_cents`、**`restricted_merchants[]`** |
| 开卡（买卡） | `POST /api/v1/cards` | `cards` | 强制 `Idempotency-Key`；姓名仅英文字母/空格/`.‘-`；必须传 `init_amount_cents >= min_amount_cents`；可能返回 **`PENDING`**（异步确认后推 `card.opened`，**严禁重复开卡**） |
| 卡片充值 | `POST /api/v1/cards/{id}/recharge` | `cards` | 强制 `Idempotency-Key`；上游免充值手续费，受 `min_recharge_cents` 限制；可能返回 **`pending`** |
| 卡余额退回 | `POST /api/v1/cards/{id}/refund` | `cards` | 强制 `Idempotency-Key`；退回后卡内**至少保留 $1（100 cents）**；可能返回 `pending` |
| 冻结 / 解冻 / 删卡 | `POST /cards/{id}/{freeze,unfreeze}`、`DELETE /cards/{id}`、`POST /cards/bulk` | `cards` | 冻结可秒级阻断后续消费；删卡余额全额退回商户余额；支持批量操作（最多 50 张） |
| 敏感卡面（卡号/CVV） | `GET /api/v1/cards/{id}/sensitive` | `cards:sensitive` | **必须配置出口 IP 白名单**；上游实时读取且记录审计、**不落库**；存在 **20 次/分钟 + 每小时次数上限（`429 reveal_limited`）** |
| 消费流水与对账 | `GET /cards/{id}/statement`、`GET /cards/{id}/transactions`、`GET /card-transactions` | `read` | `statement` 直接给出**总充值、总消费、拒付率**；流水区分 `spend / declined / refund`，含 `settle_cents`（美元实际结算）与当地币金额 |
| 托管直绑服务 | `POST /api/v1/gpt/check` + `POST /api/v1/gpt/orders`（`pay_mode="own_card"`, `card_id`）及 `direct/check`（Claude/Grok） | `gpt` | **支持指定用户自己的 `card_id` 直接开通 ChatGPT / Claude / Grok / Codex 点数**，单卡最多 3 个订阅套餐（点数不计入），**用户无需看到真实卡号/CVV** |
| 商户账户与风控状态 | `GET /api/v1/account` | `read` | 返回 `available_cents`、`frozen_cents`、`reserve_cents`（保证金）、**`debt_cents`（欠款/风险费）**、`user.status`（`active` / `restricted` / `frozen` / `closed`） |
| 实时回调 Webhook | `X-VCard-Signature`（HMAC-SHA256 + 5 分钟防重放） | 控制台配置 | **`card.opened`**、**`card.status_changed`**、**`card.transaction`**（消费/授权/退款/撤销/被拒，含 `merchant`、`status`、`amount`）、**`balance.changed`**（上游扣风险费，精确带 `card_id`、`fee_type`、`amount_cents`） |

> **为什么必须先做风控再开放发卡？**
> 所有终端用户的虚拟卡都挂在**你自己的单个 Kafuda 商户主体**下。一旦极少数违规用户刷出高拒付率（反复余额不足扣款/测卡）、在禁限商户消费、或刷爆 `cards:sensitive` 查看配额，上游会直接扣除商户的 `balance.changed` 风险费（计入 `debt_cents`）、触发 `risk_locked`，严重时整个商户账号变为 `restricted` / `frozen`，连带影响已有的 GPT 直充业务。

---

## 2. 行业单卡平台对比与关键风控补位

与市面上直连发卡行/自控 BIN 的个人单卡平台（如订阅专用型 WildCard、加密预付卡型 Dupay/PokePay/OneKey、JIT 授权控制型 Privacy.com）相比，基于 Kafuda 开放 API 的二级聚合架构存在一项核心技术差异：**Kafuda 不提供发卡行层同步 JIT 授权拦截接口，`card.transaction` 为事后异步 Webhook，且风险费直接计入商户池**。

| 对比维度 | 头部发卡平台（自控发卡行 / BIN） | 本方案（基于 Kafuda 开放 API） | 本方案补位设计 |
| --- | --- | --- | --- |
| 商户拦截时机 | 事前同步 JIT 授权拦截（白名单卡头/单商户锁卡） | 事后异步 Webhook（`card.transaction`） | **事前申请审批 + ¥100 保证金 + 托管直绑零暴露 + 默认冻结/限时消费窗 + 事后秒级自动冻卡** |
| 防批量起号 | 支付宝人脸/证件强 KYC + 高年费（$10–$16 不退） | 申请制 + ¥100 保证金托管 + 后台人工审核 | 审核页展示注册时长、历史消费、同 IP 关联号与 2FA 画像；可配申请前置门槛 |
| 拒付率与风险费 | 直接从卡余额扣拒付罚金（$0.5–$1/笔） | 上游通过 `balance.changed` 扣商户余额 / 记 `debt_cents` | 按 `card_id` 自动归因持卡人，从账户 ¥100 保证金自动扣缴，不足时冻卡禁开 |
| 销卡洗卡重开 | 销卡不退年费或限制换卡 | 正常销卡释放 1 张名额，存在低成本换卡测卡风险 | 曾触发 `risk_frozen`/高拒付/风险费的卡**禁止自助销卡重开**；正常用户增加换卡冷却与月频次上限（如 30 天内最多开卡 2 次） |
| 卡 ↔ 钱包划转 | 多数限制或延迟提现 | 支持卡余额与平台钱包余额双向划转（后台配费率） | 非删卡留 $1 + `PENDING` 交易与 72h 冷却期锁 + 保守回购汇率向下取整 + 仅回站内钱包禁无门槛套现 |
| 敏感卡面查看 | 自有系统无上游共享限流 | `cards:sensitive` 强制出口 IP 白名单 + 全商户共享小时配额 | 强制二次验证 + 单卡/单人严格频控 + 零落库 + 60 秒自动遮蔽 + 异常多 IP 查看自动冻卡 |

---

## 3. 核心设计：业务计费与五层纵深风控体系

### 3.1 总体风控与业务闭环

```mermaid
flowchart TD
    A["1. 用户提交领卡资格申请\n冻结 ¥100 风控保证金 + 填用途/签AUP"] --> R{"后台风控审核"}
    R -->|"驳回"| REJ["状态 rejected\n¥100 保证金原路退回钱包"]
    R -->|"通过"| L1["2. 获得领卡资格\n默认上限 1 张活跃卡 + 账户级保证金托管"]
    L1 --> OPEN["3. 发起开卡 / 充值\n开卡费 ¥10 + 首充汇率向上取整 / 充值汇率+费率"]
    OPEN --> L2["L2 双模式绑卡隔离\n托管直绑 own_card 零暴露 vs 受控自助绑卡"]
    L2 --> L3["L3 实时交易风控引擎\ncard.transaction Webhook 秒级审计"]
    L3 -->|"命中黑名单商户 / 高拒付 / 测卡突发"| F["自动调用 Kafuda freeze\n标记 risk_frozen + 告警运营"]
    L3 -->|"正常交易"| OK["更新本地余额与绑定服务台账"]
    W["balance.changed Webhook\n上游扣除风险费"] --> L4["L4 资金闭环与精准追偿\n按 card_id 归因到用户并扣缴 ¥100 保证金"]
    M["account 定时巡检\n余额 / reserve / debt / status"] --> L5["L5 商户池熔断保护\n异常自动暂停新开卡与高风险卡头"]
```

### 3.2 第一层：领卡资格申请审批、¥100 保证金与计费口径（事前拦截）

1. **强制登录会员制（严禁游客申请/买卡）**：虚拟卡属于长期金融工具，所有接口挂在 `UserJWTAuthMiddleware` 下，且主站独享（分销子站默认不开放，避免跨租户资金和风控归责不清）。
2. **先申请并缴纳 ¥100 保证金 → 后台审核通过才可开卡（已确认规则）**：
   - **提交申请**：未获资格前不可开卡；用户须填写**预期绑定服务/使用场景**并勾选《虚拟卡合规使用与保证金扣罚协议》（动态展示禁限商户规则与保证金扣罚条款），同时从站内钱包**缴纳并冻结 ¥100.00 风控保证金**（`default_risk_deposit = 100.00` CNY，后台可配），申请单进入 `pending_review`。
   - **审核画像与前置条件**：后台审核页展示该用户注册时长、邮箱/2FA 绑定状态、站内历史实付订单总额、同 IP 关联账号数；后台可配置是否开启申请前置门槛（如注册满 N 天 / 历史消费满 ¥X）。
   - **审核通过（`approved`）**：系统开通虚拟卡资格账户，默认授予 **1 张活跃卡片** 配额（`default_max_active_cards = 1`，审批时或事后支持按单用户/会员等级调整额度）。
   - **审核驳回（`rejected`）**：填写驳回原因后，系统**自动幂等退回 ¥100.00 保证金至用户站内钱包**；允许用户补充资料后重新申请（或由管理员拉黑禁止再申请）。
   - **保证金账户级托管与退保规则**：
     - ¥100 保证金归属于用户的虚拟卡资格账户（不随单卡重复收取）；
     - 发生违规或上游扣除风险费（`balance.changed`）时，**优先自动从账户 ¥100 保证金中扣缴**；一旦保证金不足或触发严重违规，立即冻结名下卡片并暂停开卡权限；
     - 名下**无任何活跃/处理中卡片**、无 `PENDING` 交易、距最后一笔消费满退保冷却期（默认 7 天可配）且无未结清风险费时，用户可申请「退出资格并退还保证金」，确认后退回站内钱包。
3. **审核通过后的开卡、充值、消费与划转计费规则（已确认规则）**：
   - **默认持卡上限与防洗卡**：名下 `opening` / `active` / `frozen` / `risk_frozen` / `closing` 卡片达到配额（默认 **1 张**）时禁止新开；正常注销清算完成（`deleted`）后恢复可开名额且无需再交保证金，同时限制 30 天内开卡频次（默认最多 2 次，后台可配）；曾触发 `risk_frozen` 或风险扣费的卡禁止用户自助销卡重开。
   - **开卡费**：**¥10.00 / 张**（默认 `default_open_fee = 10.00` CNY，后台可按卡头覆盖；开卡成功不退，上游明确 4xx 拒绝时幂等退回钱包）。
   - **首充金额（按上游要求 + 汇率向上取整）**：Kafuda `POST /api/v1/cards` 要求 `init_amount_cents >= min_amount_cents`（且 `<= max_amount_cents`），按平台 USD→CNY 汇率计算并**向上取整**（默认向上取整到整元 `ceil_to_yuan`，后台也支持 `ceil_to_cent`，例如 `$20 × 7.23 = 144.60 → ¥145.00`）：
     $$\text{开卡实付} = \text{开卡费 ¥10} + \lceil \text{首充美元} \times \text{平台美元汇率} \rceil$$
   - **给卡充值（平台钱包余额 → 卡内美元）**：满足上游 `min_recharge_cents`，按 **「汇率 + 充值费率」** 计算（费率 `recharge_fee_bps` 后台可配置）并向上取整：
     $$\text{钱包扣除（CNY）} = \lceil \text{充值美元} \times \text{汇率} \times (1 + r_{\text{recharge}}) \rceil$$
   - **卡片消费（平台不计算）**：用户持卡在外部商户消费直接按卡组织与上游规则扣减卡内美元余额，**平台不对消费做任何额外汇率换算或手续费计算**；平台仅同步流水用于对账展示与实时风控。
   - **卡内余额 → 平台账号余额（转出划转）**：底层调用 `POST /api/v1/cards/{id}/refund`（遵循上游「正常转出后卡内至少保留 $1」规则，清空剩余 $1 须走删卡清算）；按**后台配置的划转手续费率 `transfer_out_fee_bps`** 扣除手续费并用保守回购汇率向下取整入账平台钱包：
     $$\text{钱包到账（CNY）} = \lfloor \text{转出美元} \times \text{回购汇率} \times (1 - r_{\text{transfer\_out}}) \rfloor_{0.01}$$

### 3.3 第二层：双模式「使用卡片绑定服务」——从根源消灭违规面

- **模式 A：托管直绑（Managed Binding，主推零暴露体验）**
  - **适用服务**：ChatGPT（Plus / Pro / Codex 点数）、Claude、Grok（直接复用 Kafuda §6 / §7 的 `pay_mode: "own_card"` + `card_id`）。
  - **业务流程**：用户在「我的虚拟卡」选中名下卡片 → 点击「绑定/开通服务」→ 选择套餐并粘贴临时 Session → 后端调用 `POST /api/v1/gpt/check`（或 `/direct/check`）+ `POST /api/v1/gpt/orders`（传入该用户的 `card_id`）。
  - **风控收益**：**用户全程无需看到真实卡号与 CVV**，彻底杜绝倒卖卡号、刷禁限商户与测卡，且不消耗 Kafuda `cards:sensitive` 配额；本地校验单卡最多 3 套餐限制（点数不计），完成后由上游自动关闭续费。

- **模式 B：受控自助绑卡（Guided Self-Binding，覆盖 Cursor / OpenAI API / Midjourney / AWS / Cloudflare 等外部服务）**
  - **步骤 1（服务绑定登记）**：用户登记拟绑定目标服务（预设服务目录含账单地址规范与建议预留余额），落库 `vcard_service_bindings`。
  - **步骤 2（默认冻结 + 限时消费窗）**：支持开启 **「安全锁模式（消费窗）」**——卡片平时保持 `FROZEN`；绑卡或待扣费前点击 **「临时解锁 15 分钟」** → 后端调 `POST /cards/{id}/unfreeze` 并投递 15 分钟后自动 `freeze` 的延时任务（或在预期首笔授权完成后提示一键复冻），最大限度消除遗忘退订导致的余额不足拒付和盗刷风险。
  - **步骤 3（敏感卡面受控展示）**：
    - 查看完整卡号/CVV/有效期必须通过**二次身份验证**（账号密码 / 邮箱验证码 / 2FA TOTP）；
    - **零落库原则**：卡号与 CVV 绝不入库、绝不写日志，实时调用 `GET /api/v1/cards/{id}/sensitive` 返回前端，默认脱敏展示，**60 秒倒计时自动遮蔽**并叠加用户 ID 水印；
    - **双层限流**：单卡每小时最多查看 **3 次**、每日最多 **10 次**；单用户每小时最多 **5 次**；短时间多地域/多 IP 查看自动触发冻结。

### 3.4 第三层：实时交易监控与自动熔断引擎（事中秒级止损）

依托 Kafuda **`card.transaction`** Webhook（10 秒内返回 2xx，异步落库并评估规则）+ 定时 `GET /cards/{id}/statement` 兜底巡检：

| 风险规则 | 触发条件（后台阈值可配） | 自动处置动作 |
| --- | --- | --- |
| **R1 禁限/黑名单商户** | `merchant` / `description` 命中卡头 `restricted_merchants` 或平台黑名单（赌博、成人、加密交易所、汇款/套现、灰产关键词） | **立即调 Kafuda `freeze`** → 标 `risk_frozen` → 禁止转出与自助销卡 → 记录高危事件并通知管理员（Telegram/邮件） |
| **R2 高频测卡突发** | 10 分钟内出现 ≥ 2 笔 `DECLINED` | **立即自动 `freeze`** → 标 `risk_frozen` → 暂停用户开卡权限，需人工复核解冻 |
| **R3 累计拒付率熔断** | 单卡 24h 内连续 ≥ 2 笔 `DECLINED`，或累计交易 ≥ 3 笔且拒付率 > **15%**（结合 `statement` 校验） | 第 1 笔余额不足拒付发站内/邮件强提醒；达到熔断线立即 **`freeze`**，要求先充值或确认取消外部订阅后才允许解冻 |
| **R4 场景偏离监控** | 消费商户明显偏离申请时声明的合法绑定场景 | 首笔告警记风控分；严格模式下直接 `freeze` 待审核 |
| **R5 低余额续费预警** | 存在活跃周期性绑定服务且卡余额 < 预期续费额或 < `$1.50` | 定时提醒用户充值或冻结防拒付；连续忽略可自动转入休眠冻结 |
| **R6 异常多 IP 查卡密** | 同一张卡 24h 内被 ≥ 3 个不同地域 IP 查看敏感信息 | 锁定敏感查看 + 自动 `freeze` + 触发安全核查 |

### 3.5 第四层：资金闭环、双向划转防套利与上游风险费追偿

1. **统一经由平台钱包结算与双向划转**：`recharge_fee_bps`（钱包 → 虚拟卡充值费率）与 `transfer_out_fee_bps`（虚拟卡 → 平台钱包转出手续费率）在后台分别配置，同时支持实时汇率（复用 `kafuda/fx.go`）或后台固定汇率及地板价。
2. **卡转钱包防套利与防穿仓护栏**：
   - 非注销转出严格遵守 Kafuda **至少保留 $1（100 cents）**；
   - 保守回购汇率（`min(历史转入加权汇率, 当前汇率)`）扣除 `transfer_out_fee_bps` 并向下取整，且资金仅回平台钱包（严禁无门槛套现）；
   - 存在 `PENDING` 授权、卡处于 `risk_frozen`、存在未结清风险欠款、或距最后一笔消费不足冷却期（默认 72h，可配）时，**禁止转出与删卡**。
3. **上游风险费自动归因扣缴**：收到 **`balance.changed`** Webhook（`card_id`、`fee_type`、`amount_cents`、`reason`）后，定位持卡人 → 落库 `vcard_risk_charges` → **自动从账户 ¥100 保证金扣除**；保证金不足时顺延扣减钱包或记欠款，并冻结名下全部卡片、禁止新开卡与转出。

### 3.6 第五层：商户资金池与全局熔断（保护整站）

后台定时轮询 `GET /api/v1/account`：
- `user.status != "active"` 时，**全局自动暂停新开卡与卡充值**并立即通过 Telegram 告警运营；
- `available_cents` 低于安全水位时，自动暂停新开卡（保留查卡与冻结能力）并提醒补足上游余额；
- `debt_cents > 0` 或 `reserve_cents < reserve_target_cents` 时，在后台风控看板高亮置顶告警。

---

## 4. 系统架构设计与仓库落点

严格遵循仓库模块化单体架构（参考 `internal/modules/smsverify/` 与 `internal/modules/kafudagpt/`，不侵入 `kafudagpt` 既有直充边界，确保 `internal/architecture/` 全量测试通过）。

### 4.1 模块目录规划

```text
internal/
  modules/
    vcard/
      domain/                      # 纯领域模型（禁止 import GORM/Gin）
        product.go                 # 卡头产品与本地定价配置
        application.go             # 领卡资格申请单与用户虚拟卡资格/保证金账户
        card.go                    # 用户虚拟卡聚合、状态机与风控标记
        operation.go               # 幂等操作单（open/recharge/refund/freeze/unfreeze/delete）
        transaction.go             # 卡片交易流水与拒付统计
        binding.go                 # 卡片绑定服务记录（hosted_direct / self_managed）
        risk.go                    # 风控策略、风控事件、风险费追偿、查卡审计
        setting.go                 # Kafuda 虚拟卡配置（加密密钥、Webhook Secret、风控全局开关）
      contract/                    # 模块对外端口与错误定义
        gateway.go                 # Kafuda 虚拟卡 Gateway 接口
        store.go                   # 持久化 Store 与 UnitOfWork 接口
        ports.go                   # WalletPort、FXRateProvider、DirectBindPort、RiskLimiter、Notifier
        errors.go                  # 领域与传输层脱敏错误
      application/                 # 纯业务用例（零 GORM / Gin / asynq 依赖）
        catalog_service.go         # 卡头同步、开卡费与汇率/费率试算
        application_service.go     # 领卡资格申请、¥100 保证金冻结/退保、后台审批（通过/驳回）
        card_service.go            # 审核通过后开卡、查询、敏感信息二次验证查看、消费窗临时解锁
        funding_service.go         # 给卡充值、卡→钱包划转、删卡清算
        binding_service.go         # 服务绑定目录、托管直绑调度、自助绑卡台账
        risk_engine.go             # 事前准入校验、事中交易规则评估与自动熔断、事后风险费扣缴
        webhook_service.go         # Webhook 验签、去重与事件分发处理
        reconcile_service.go       # PENDING 操作轮询对账、statement 拒付率巡检、商户账户水位监控
        admin_service.go           # 后台风控处置、批量冻卡、保证金释放、运营统计
      infrastructure/
        gormstore/                 # 唯一允许 import GORM 的层（兼容 SQLite 与 PostgreSQL）
          store.go
          migrations.go
        kafudacard/                # Kafuda 虚拟卡 HTTP 客户端 + HMAC Webhook 验签器
          client.go
          webhook_verify.go
      transport/
        http/
          user_handler.go          # 前台用户接口（/api/v1/vcards/...）
          admin_handler.go         # 后台运营与风控接口（/api/v1/admin/vcards/...）
          webhook_handler.go       # 上游回调入口（POST /api/v1/webhooks/kafuda）
          routes.go
        presenter/
          card.go                  # 买家脱敏视图（严禁泄露上游成本、商户余额、原始错误）
  bootstrap/
    vcard/                         # 依赖装配、钱包桥接、asynq 任务注册、FX 注入
      module.go
      wallet_adapter.go
  workflows/
    vcardbind/                     # 跨模块编排：用户自有卡 -> Kafuda own_card 直绑 ChatGPT/Claude/Grok
      application/
        service.go
```

### 4.2 核心数据库表设计（兼容 SQLite & PostgreSQL）

1. **`vcard_settings`**：加密存储 Kafuda API Key（复用 `crypto` AES-256-GCM）、Webhook Signing Secret（加密存储）、出口 IP 白名单提示、全局售卡开关、**默认单人最大活跃卡数（默认 `1`）**、**默认开卡费（默认 `10.00` CNY）**、**默认申请保证金（默认 `100.00` CNY）**、汇率模式/地板价、**向上取整精度（默认 `ceil_to_yuan` 向上取整到元）**、**充值费率 `default_recharge_fee_bps`**、**卡转钱包划转手续费率 `default_transfer_out_fee_bps`**、30 天最大开卡频次、转出/退保冷却期与风控阈值 JSON。
2. **`vcard_products`**：上游 `product_code` 唯一键，同步保存 `name`、`network`、`issuing_area`、`open_fee_cents`、`min_amount_cents`、`max_amount_cents`、`min_recharge_cents`、`restricted_merchants_json`；本地维护 `display_name_json`（三语白标名）、`supported_scenes_json`、`sell_open_fee`（为空继承全局 ¥10.00）、`recharge_fee_bps`（为空继承全局充值费率）、`transfer_out_fee_bps`（为空继承全局划转费率）、`enabled`。
3. **`vcard_user_accounts`（用户虚拟卡资格与保证金账户）**：
   - `user_id`（唯一索引）、`status`（`unapplied` / `pending_review` / `approved` / `suspended` / `exiting` / `banned`）
   - `max_active_cards`（审核通过默认写入 `1`，后台可单用户调额）
   - `deposit_required`（应缴保证金，默认 `100.00`）、`deposit_held`（当前托管保证金余额）、`deposit_deducted`（累计违规/风险费扣缴额）、`risk_debt_amount`（保证金扣完后仍欠平台的风险费）
   - `approved_by_admin_id`、`approved_at`、`last_card_tx_at`（退保冷却期校验）、`version`（乐观锁）。
4. **`vcard_applications`（领卡资格申请与审批记录）**：
   - `id`、`application_no`（唯一键）、`user_id`、`status`（`pending_review` / `approved` / `rejected` / `cancelled`）
   - `declared_scene`（预期绑定服务/用途说明）、`aup_version`、`aup_accepted_at`、`aup_accepted_ip`
   - `deposit_amount`（本次缴纳保证金，默认 `100.00`）、`wallet_debit_ref` / `wallet_refund_ref`（幂等钱包流水号，驳回时原路自动退回）
   - `reviewed_by_admin_id`、`reviewed_at`、`reject_reason`、`granted_max_cards`。
5. **`vcard_cards`**：
   - `id`、`card_no`（本站唯一展示号，如 `VC2026...`）、`user_id`（索引）、`product_code`、`upstream_card_id`（唯一可空索引，`PENDING` 创建完成前可能为空）、`last4`、`holder_name`
   - `status`：`opening` / `active` / `frozen` / `risk_frozen` / `closing` / `deleted` / `open_failed`
   - `available_cents`（美元美分镜像）、`risk_locked`（上游标记）、`auto_freeze_at`（消费窗定时复冻时间）、`ever_risk_flagged`（触发过风控标记，禁止自助销卡重开）
   - `declared_scene`、`decline_count_total`、`decline_count_24h`、`tx_count_total`、`last_tx_at`、`hosted_plan_count`（已用于托管直充套餐计数，上限 3）、`version`（乐观锁）。
6. **`vcard_operations`**（强幂等与资金对账核心表）：
   - `id`、`operation_no`（唯一键，直接作为发往 Kafuda 的 `Idempotency-Key`）、`user_id`、`card_id`
   - `op_type`：`open` / `recharge` / `refund` / `freeze` / `unfreeze` / `delete`
   - `status`：`pending` / `succeeded` / `failed` / `needs_review`
   - `usd_cents`、`open_fee_local`、`fund_local_amount`、`fee_local_amount`、`total_local_amount`、`fx_rate_snapshot`、`fee_bps_snapshot`、`rounding_mode`
   - `wallet_debit_ref` / `wallet_refund_ref`、`next_poll_at`、`poll_attempts`、`error_code`。
7. **`vcard_transactions`**：`upstream_auth_id` 唯一索引、`card_id`、`user_id`、`tx_type`、`status`、`merchant`、`description`、`local_amount`、`local_currency`、`settle_cents`、`risk_flagged`、`matched_binding_id`、`occurred_at`。
8. **`vcard_service_bindings`**：`card_id`、`user_id`、`service_code`、`service_name`、`bind_mode`（`hosted_direct` / `self_managed`）、`account_hint`（严禁存密码或 Session）、`expected_amount_cents`、`billing_cycle`、`next_bill_at`、`status`、`upstream_order_id`。
9. **`vcard_risk_events` / `vcard_risk_charges` / `vcard_reveal_audits` / `vcard_webhook_events`**：风控熔断事件、上游 `balance.changed` 风险费扣缴、敏感查看审计（IP/UA/时间）、Webhook `event_id` 幂等去重表。

---

## 5. 关键业务链路与状态机

### 5.1 申请资格与审核通过后开卡时序（严守 SQLite 无事务外呼规则）

```mermaid
sequenceDiagram
    actor User as 已登录用户
    participant API as vcard UserHandler
    participant Admin as 后台管理员
    participant DB as 本地DB + Wallet
    participant KF as Kafuda API
    participant WH as Webhook / 轮询对账

    Note over User,Admin: 阶段一：领卡资格申请与 ¥100 保证金审批
    User->>API: POST /api/v1/vcards/application (用途场景 + 同意AUP与保证金协议)
    API->>DB: 短事务: 扣减钱包 ¥100(ref=vcard:deposit:APP1) + 写 application(pending_review)
    DB-->>API: 提交成功
    API-->>User: 申请已提交，等待审核
    alt 审核驳回
        Admin->>DB: POST /admin/vcards/applications/:id/reject -> 标记 rejected + 幂等退回 ¥100 至钱包
    else 审核通过
        Admin->>DB: POST /admin/vcards/applications/:id/approve -> account=approved, max_active_cards=1
    end

    Note over User,WH: 阶段二：资格通过后开卡（¥10 开卡费 + 首充按汇率向上取整）
    User->>API: POST /api/v1/vcards (product_code, 英文持卡人名, 首充美元 >= min_amount_cents)
    API->>DB: 短事务: 校验 approved + 保证金足额 + 活跃卡数 < 1 + 扣钱包(¥10 + ceil(USD*FX)) + 写 card(opening)/op(pending)
    DB-->>API: 事务提交成功
    Note over API,KF: 严禁在事务内发外部HTTP请求
    API->>KF: POST /api/v1/cards (Idempotency-Key: OP1)
    alt 返回 ACTIVE
        API->>DB: 短事务: card->active + op->succeeded
        API-->>User: 开卡成功(返回卡尾号与脱敏信息)
    else 返回 PENDING 或 网络超时/5xx
        API-->>User: 开卡确认中(前端轮询状态, 绝不重复开卡/绝不误退钱包)
        WH->>KF: card.opened 回调 或 定时轮询 GET /cards/{id}
        WH->>DB: 终态收敛(active 或 open_failed+幂等退回 ¥10 与首充额)
    else 明确 4xx 业务拒绝
        API->>DB: 短事务: card->open_failed + op->failed + 幂等退回 ¥10 与首充额(保留已审通过资格与¥100保证金)
        API-->>User: 返回脱敏失败提示
    end
```

### 5.2 卡片状态机

```mermaid
stateDiagram-v2
    [*] --> opening : 资格通过后提交开卡并扣款
    opening --> active : 上游返回 ACTIVE / card.opened
    opening --> open_failed : 上游明确 4xx 拒绝并退回开卡费与首充
    active --> frozen : 用户手动冻结 / 消费窗到期自动复冻
    frozen --> active : 用户解冻 / 开启 15 分钟消费窗
    active --> risk_frozen : 命中黑名单商户 / 拒付熔断 / 异常查看 / 上游 risk_locked
    frozen --> risk_frozen : 上游风控锁卡 / 风险费欠款
    risk_frozen --> active : 管理员复核通过且结清欠款后解冻
    active --> closing : 满足冷却期且无 PENDING 交易发起删卡
    frozen --> closing : 满足冷却期且无 PENDING 交易发起删卡
    risk_frozen --> closing : 管理员强制清算删卡
    closing --> deleted : 上游 DELETE 成功 + 余额按转出规则划回钱包
```

---

## 6. 接口与前后台页面规划

### 6.1 前台用户端（严格白标，三语齐备，无上游品牌字样）
- **新增路由**（`frontend/user/src/views/` 兜底，兼容全套 5 个店面模板，并在个人中心增加「虚拟卡」导航入口）：
  1. `/vcards`（虚拟卡大厅 & 申请引导 / 我的卡片）：
     - **未申请 / 待审核 / 已驳回态**：展示领卡规则（申请缴可退保证金 **¥100**、审核通过后默认限领 **1 张**卡、开卡费 **¥10/张**、首充按上游要求及汇率向上取整）+ 申请表单（选用途场景、勾选协议、提交冻结 ¥100，余额不足一键跳转钱包充值）；审核中展示状态，驳回展示原因并提示 ¥100 已退回钱包；
     - **已通过态**：顶部显示账户状态条（托管保证金 ¥100、已领卡 `0/1` 或 `1/1`、申请退保入口）、可开卡头卡片，以及「我的卡片」列表（尾号、美元余额、状态徽章、已绑定服务标签、拒付健康度指示、快捷操作：充值/划转/绑定服务/查看卡面/消费锁）。
  2. `/vcards/new` 或抽屉弹窗（审核通过后的开卡向导）：
     - 仅在 `account.status === 'approved'` 且当前活跃卡数 `< max_active_cards`（默认 1 张）且保证金足额时进入；
     - 选卡头 → 填持卡人英文名 & 首充美元金额（校验上游 `min_amount_cents`～`max_amount_cents`）→ 实时分项展示钱包实付：**开卡费 ¥10.00 + 首充金额（`$` × 汇率向上取整 = `¥整数`）= 合计实付** → 立即开卡。
  3. `/vcards/:cardNo`（单卡管理与绑卡工作台）：
     - **Tab 1：绑定服务**：
       - **一键托管直绑**（ChatGPT / Claude / Grok：选套餐 + 贴临时 Session + 进度条，零卡号暴露）；
       - **自助绑卡指引**（Cursor / OpenAI API / Midjourney / AWS 等：登记绑定服务 + 账单地址一键复制 + 「解锁 15 分钟用于绑卡」安全窗开关）。
     - **Tab 2：卡面敏感信息（受控查看）**：二次验证（密码/验证码/2FA）→ 60 秒自动遮蔽倒计时 + 水印 + 剩余查看次数提示。
     - **Tab 3：充值、划转与注销**：
       - **平台钱包 → 卡片充值**：输入充值美元额（≥ `min_recharge_cents`），实时展示「汇率 + 充值费率 + 向上取整」后的钱包扣除明细；
       - **卡内余额 → 平台钱包划转**：展示可转出余额（扣除须保留的 $1）、回购汇率、后台设置的划转手续费率与预计钱包到账额（冷却期或有 `PENDING` 交易时展示明确原因）；
       - **注销卡片**：满足冷却期后销卡，将剩余全部卡余额按转出规则划回钱包并释放持卡名额（风控冻结卡不可自助销卡）。
     - **Tab 4：交易与风控记录**：实时消费/退款/被拒流水（原样展示卡内美元结算额与商户币种，不叠加平台费）、拒付率健康条、风控提醒与解冻申诉入口。

### 6.2 后台管理端（`frontend/admin/` + RBAC 精确分权）
- **对接管理 → 虚拟卡配置**（`system_admin`）：Kafuda API Key（复用或独立配置）、Webhook 地址复制与 Secret 配置、全局售卡开关、默认持卡数（1）、开卡费（¥10）、申请保证金（¥100）、汇率模式与向上取整规则、**充值费率 & 卡/钱包划转手续费率设置**、商户账户实时水位（余额 / 冻结 / 保证金 / 欠款 / 状态）与测试连接。
- **虚拟卡管理 → 卡头与定价**（`operations` / `integration`）：同步 `GET /api/v1/card-products`、配置三语白标名、卡头级开卡费/充值费率/划转手续费率覆盖、适用场景与禁限商户展示。
- **虚拟卡管理 → 领卡申请审批**（`support`）：待审核列表（展示用户注册时间、历史消费、同 IP 关联号、邮箱/2FA、申请用途、¥100 保证金缴纳凭证）、一键通过（默认授额 1 张，可改额）或驳回（自动退还 ¥100 保证金）、以及用户退保申请审核。
- **虚拟卡管理 → 用户卡片与风控中心**（`support` / `finance`）：
  - 全量用户卡片与资格账户检索（按用户、尾号、状态、`risk_frozen`、保证金状态、拒付率排序）；
  - 单卡/批量冻结、解冻、强制同步（`POST /cards/{id}/sync`）、强制删卡清算（`POST /cards/bulk`）、单用户持卡上限调整与封禁；
  - **风控规则配置页**：黑名单商户关键词、连续拒付熔断次数、拒付率红线、查卡频控、30 天开卡频次、转出/退保冷却天数、是否强制开启消费锁；
  - **风控事件与风险费追偿台账**：所有自动熔断记录、上游 `balance.changed` 风险扣费与用户 ¥100 保证金扣缴状态、一键人工审核解冻或拉黑用户。

### 6.3 后台 RBAC 角色映射（同步写入 `internal/authz/bootstrap.go`）
- `system_admin`：`/admin/vcards/settings`、`/admin/vcards/risk-policy`、`/admin/vcards/account-health`
- `integration` / `operations`：`/admin/vcards/products`、`/admin/vcards/products/sync`、`/admin/vcards/products/:code`
- `support`：`/admin/vcards/applications`、`/admin/vcards/applications/:id/{approve,reject}`、`/admin/vcards/accounts`、`/admin/vcards/accounts/:user_id/quota`、`/admin/vcards/cards`、`/admin/vcards/cards/:id`、`/admin/vcards/cards/:id/{freeze,unfreeze,sync,risk-review}`、`/admin/vcards/risk-events`
- `finance`：`/admin/vcards/operations`、`/admin/vcards/transactions`、`/admin/vcards/risk-charges`、`/admin/vcards/accounts/:user_id/release-deposit`

---

## 7. 分阶段开发计划（V01–V12）

| 阶段 | 编号 | 任务名称 | 依赖 | 核心交付物与验收标准 |
| --- | --- | --- | --- | --- |
| **Phase 1<br>底座与上游** | **V01** | Kafuda 虚拟卡客户端与统一 Webhook 网关 | 无 | 实现 `kafudacard.Client`（全量虚拟卡 API、强制 `Idempotency-Key`、HTTPS/禁重定向、429 退避、脱敏错误）与 `POST /api/v1/webhooks/kafuda`（HMAC-SHA256 + 5 分钟防重放 + 事件去重表），全量 mock 单测通过 |
| | **V02** | `vcard` 模块数据层、加密配置与钱包桥接 | V01 | 建表迁移（SQLite + PostgreSQL 双库验证）、`WalletPort` 幂等扣/退/保证金冻结桥接、后台配置读写与 `internal/architecture/` 架构分层测试通过 |
| | **V03** | 卡头目录同步与定价/汇率/划转费率引擎 | V02 | 同步 `GET /api/v1/card-products`、复用 `kafuda/fx.go` 汇率引擎实现开卡费（¥10）+ 首充按汇率向上取整 + 充值按「汇率+费率」向上取整 + 卡转钱包按「回购汇率-划转费率」试算，后台卡头与费率配置 API + RBAC 覆盖测试通过 |
| **Phase 2<br>申请、开卡与划转** | **V04** | 领卡资格申请、¥100 保证金托管与后台审批 | V02 | 实现用户提交申请（冻结钱包 ¥100 保证金、记录用途与 AUP）、后台审批画像与通过（默认授额 `max_active_cards = 1`）/驳回（幂等退回 ¥100）、以及无卡过冷却期退保退出流程与并发单测 |
| | **V05** | 审核通过后开卡（¥10 + 首充向上取整）与异步 `PENDING` 收敛 | V03、V04 | 校验资格 `approved`、保证金足额、活跃卡数 `< 配额` 与 30 天开卡频次；扣钱包（¥10 + 向上取整首充额）后发 `POST /cards` 幂等开卡，处理 `card.opened` 回调与轮询对账；4xx 明确失败退回 ¥10 与首充且保留资格与保证金 |
| | **V06** | 卡片充值、卡↔钱包双向划转与删卡清算 | V05 | 实现钱包→卡充值（上游最低额校验 + 汇率与费率向上取整 + `pending` 对账）、卡→钱包划转（留 `$1` 校验 + 冷却期锁 + 无 `PENDING` 交易校验 + 按后台费率扣手续费入账钱包）、删卡清算（风控卡禁自助销卡）与释放持卡配额 |
| **Phase 3<br>风控与防违规** | **V07** | 五层风控核心引擎、自动熔断与风险费追偿 | V01、V05、V06 | 实现规则引擎（R1 禁限/黑名单商户、R2 突发测卡、R3 拒付率熔断、R4 场景偏离、R6 多 IP 查密）、`card.transaction` 秒级自动 `freeze`、定时 `statement` 巡检、商户水位监控，以及 `balance.changed` 风险费自动从账户 ¥100 保证金扣缴与欠款封控 |
| **Phase 4<br>绑卡服务** | **V08** | 托管直绑服务（`own_card` 零卡号暴露） | V05、V07 | 在 `internal/workflows/vcardbind/` 编排用户自有卡直绑 ChatGPT / Claude / Grok（复用 Kafuda `own_card` + `card_id`）、单卡 3 套餐限额校验、Session 零落盘与异步进度追踪 |
| | **V09** | 受控自助绑卡、二次验证查卡与「15 分钟消费锁」 | V05、V07 | 实现服务绑定目录与台账、二次验证（密码/邮箱码/2FA）+ 限次限频查看 `cards:sensitive`（绝不落库）+ 审计日志 + 「临时解锁 N 分钟自动复冻」定时任务 |
| **Phase 5<br>前后台 UI** | **V10** | 管理后台申请审批、卡头定价与风控控制台 | V03、V04、V07 | 在 `frontend/admin/` 新增虚拟卡配置、领卡申请审批（含风控画像）、卡头定价与费率、用户卡片/配额管理、风控策略/事件/风险费追偿页面，补齐三语 `frontend/admin/src/i18n/index.ts` 与路由权限 |
| | **V11** | 前台用户端申请页、卡片大厅与绑卡工作台 | V04、V06、V08、V09 | 在 `frontend/user/` 实现资格申请（¥100 保证金）、开卡向导（¥10 + 首充向上取整明细）、充值与双向划转、托管直绑、自助绑卡（60s 自动隐藏卡面 + 水印 + 15 分钟消费锁）、退保与交易风控明细页，三语全白标、适配现有 5 套店面模板 |
| **Phase 6<br>联调与验收** | **V12** | 并发资金安全、风控对抗演练与上线灰度 | V01–V11 | SQLite & PostgreSQL 并发压测（并发申请/并发开卡超 1 张防护）、Webhook 伪造/重放/乱序测试、拒付熔断/黑名单商户/风险费扣保端到端演练、全量 `go test ./...` + 前后台构建测试通过，先小额度白名单内测灰度 |

---

## 8. 已确认规则与剩余待确认项

### 8.1 已确认的业务规则（直接作为系统默认值）
1. **先申请审批、后领卡**：用户须先提交领卡资格申请并缴纳 **¥100.00 保证金**，由后台管理员审核通过后才获得开卡资格（审核驳回自动原路退回 ¥100 至站内钱包）。
2. **默认持卡上限**：审核通过后，每个用户默认只可领取 **1 张** 活跃卡片（后台支持针对单用户或等级调额；正常注销旧卡清算后可用同一资格再开新卡，无需重复交保证金，带防洗卡频次控制）。
3. **开卡费用与首充**：审核通过后开一张卡扣 **¥10.00**（成功不退，明确失败退回）；首充金额严格按上游卡头 `min_amount_cents` 要求，**按平台汇率计算并向上取整**（默认向上取整到整元，如 `$20 × 7.23 = 144.60 → ¥145.00`）。
4. **给卡充值（钱包 → 卡）**：满足上游 `min_recharge_cents` 要求，按 **「汇率 + 充值费率」** 计算并向上取整，费率在后台可配置。
5. **卡片消费**：消费直接从卡内美元余额扣除，**平台不额外计算汇率或手续费**，仅实时同步消费/被拒流水用于展示与风控熔断。
6. **卡内余额 ↔ 平台账号余额双向划转**：支持卡内美元划转回平台钱包余额（非删卡须遵守上游至少留 $1 规则，且过未结算冷却期/无 `PENDING` 交易），**按后台配置的划转手续费率收取手续费**，采用保守回购汇率防套利。
7. **保证金风控闭环**：¥100 保证金在账户级持续托管；发生违规或上游扣风险费（`balance.changed`）时自动优先扣缴；名下无活跃卡且过冷却期无未结风险费时可申请退出资格退还保证金。

### 8.2 动手开发前剩余待确认的 3 个细节
1. **上游权限与部署前提**：你的 Kafuda 账号是否已开通 `cards` 与 `cards:sensitive` 权限，且服务器具备**固定公网出口 IP**（Kafuda 强制 `cards:sensitive` 必须绑 IP 白名单）与 **HTTPS 回调域名**？
2. **绑卡模式优先级**：首期采用**「模式 A（ChatGPT/Claude/Grok 托管直绑，零卡号暴露）+ 模式 B（受控自助绑卡，默认 15 分钟消费锁）」双轨并行**，还是先仅开放其中一种？
3. **向上取整粒度与冷却期默认值**：
   - 首充/充值「向上取整」默认按**整元向上取整**（如 `144.01 → 145.00`）是否符合预期？
   - 卡转钱包冷却期默认 **72 小时**、销卡后退出退还 ¥100 保证金冷却期默认 **7 天**（均支持后台修改）是否合适？
