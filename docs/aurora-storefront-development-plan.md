# Aurora 独立店面模板与增值模块开发计划

| 项目 | 内容 |
| --- | --- |
| 更新日期 | 2026-12-05 |
| 需求校准 | 对标 `https://card.danew.cc/` 完整复刻其页面结构、视觉体系与增值能力；采用**独立店面模板（`aurora`）**实现，不改动现有 `classic` / `vault` / `atelier` 模板，并纳入后台可视化配置、交互式视频教程、结账开票（含附加费与计算器）及接码专区 |
| 整体状态 | Phase 1（A01–A05）已完成并通过 Go/前台/后台验证，继续推进 Phase 2（A06–A07） |
| 原始依据 | 当前仓库分支 `kafuda`（`d81d9d21` / `v0.2.27`）及 `https://card.danew.cc/` 桌面浅/深色、移动端 `390×844` 实测结构 |
| 使用入口 | 在新会话或 Plan 模式中指定任务编号（如 `A01`），先核查现状，再生成该任务的实施计划 |
| 仓库约束 | [AGENTS.md](../AGENTS.md)、[README.md](../README.md) |

## 0. 任务选择与会话续接

### 0.1 使用约定

1. 指定任务编号时按对应任务卡执行；只说「继续」时，按第 0.2 节依赖顺序选择下一项未完成任务。遇到外部依赖未决（如接码上游 API 选型、正式开票税率/退款口径），记录阻塞项并优先推进可独立验收的任务。
2. 实施前先沿真实调用链核查现状，区分已实现、部分实现和待实现；不仅凭复选框判断进度。
3. **严格隔离现有模板**：`classic`（`frontend/user/src/views/*`）、`vault`（`frontend/user/src/templates/vault/*`）、`atelier`（`frontend/user/src/templates/atelier/*`）的既有样式与交互保持原样，仅在共享注册点（模板枚举、路由壳层分发、必要后端扩展）做向后兼容接入。
4. **保持既有业务兼容**：不破坏普通商品、卡密自动发货、人工交付、Kafuda GPT Direct、Quefa 自动直充、管理员订单交付协助页、游客查单及分销控制台的既有逻辑；Kafuda / Quefa 前台文案持续保持严格白标（禁止出现 `kafuda` / `quefa` / `tibo.ink`）。
5. 每个阶段结束按第 7 节执行完整验证（Go `gofmt` / `go vet` / `go test`、前端 `pnpm run test && pnpm run build`，并清理 `dist/` 产物），经人工确认后再按单任务粒度提交 commit。

### 0.2 任务总览

| 完成 | 编号 | 阶段 | 任务 | 依赖 | 完成标志 |
| --- | --- | --- | --- | --- | --- |
| [x] | A01 | Phase 1 模板核心 | Aurora 模板注册、路由外壳分发与后台切换 | 无 | 后台可切换 `aurora`，前台支持 `?template=aurora` 预览与缺页自动回退 `classic`，零影响既有模板 |
| [x] | A02 | Phase 1 模板核心 | Aurora 视觉令牌、双色主题与全局布局壳 | A01 | `AuroraLayout.vue`、浅/深色切换、磨砂顶栏、深海蓝 Footer + CTA、悬浮客服胶囊、首次欢迎弹窗、三语完备 |
| [x] | A03 | Phase 1 模板核心 | 首页高转化结构（Hero / 多区价目矩阵 / Bento / 5 列 SKU 卡 / 动态） | A02 | 首页完整呈现左右分栏 Hero、多区可折叠价目表（最低价标绿+点价直购）、业务一览 Bento、内嵌 SKU 商品卡、公告条 |
| [x] | A04 | Phase 1 模板核心 | 商品列表、快速购买弹窗与商品详情页 | A02、A03 | `/products` 分类计数筛选与 5 列网格；`/products/:slug` 2 栏详情、教程引导条、兼容 Kafuda/Quefa 分组规格与价格排序 |
| [x] | A05 | Phase 1 模板核心 | 购物链路、查单、直充交付页与次级页面覆写 | A02、A04 | Cart / Checkout / Payment / OrderDetail / GuestOrders / GuestOrderDetail / Notice / Blog / About / Auth 风格统一，直充交付与管理员代操作全通 |
| [ ] | A06 | Phase 2 配置与教程 | 后台可视化店面运营配置（`aurora_config`） | A02、A03 | 站点 `site` 设置支持配置欢迎弹窗、悬浮客服、Hero 徽章、价目矩阵、推广卡、页脚 CTA；无表迁移，保存即生效 |
| [ ] | A07 | Phase 2 配置与教程 | 交互式视频教程页（`/tutorials/:slug`）与商品页联动 | A02、A06 | 支持章节列表、已看计数、倍速、图文时间戳跳转（`#t=`）、一键复制链接、FAQ 折叠及商品详情上下文入口 |
| [ ] | A08 | Phase 3 结账开票 | 后端订单开票模型、附加费计价与后台管理 | A05 | 订单预览/下单支持开票附加费（如 10%）服务端核算与入库，兼容余额/优惠券/促销/手续费/退款，后台可查看与管理开票记录 |
| [ ] | A09 | Phase 3 结账开票 | 前台结算开票表单与 `/invoice` 发票计算器页 | A05、A08 | 结算页勾选开票实时展开抬头/税号/邮箱/备注并联动应付金额；`/invoice` 提供试算器、费率说明、流程与购买须知 `#notes` |
| [ ] | A10 | Phase 4 接码专区 | 接码上游接入、领域模型与独立后端模块骨架 | A01、第 6 节确认 | 新增 `internal/modules/smsverify/` 严格通过分层测试；支持上游密钥加密落库、服务与国家目录缓存及 RBAC 配置页 |
| [ ] | A11 | Phase 4 接码专区 | 接码下单扣款、验证码轮询与超时自动退款 | A10 | 完整实现余额/在线支付扣款、取号、异步轮询验证码、2 分钟未收码取消/原路退余额与并发防重入 |
| [ ] | A12 | Phase 4 接码专区 | 接码专区前台三步页（`/sms`）与全站回归验收 | A02、A10、A11 | `/sms` 三步选服务→选国家（搜索+实时库存/价格）→下单收码/取消退款全通；完成 A01–A12 全矩阵回归验收 |

### 0.3 可复制的会话提示

**开始规划单个任务：**

```text
请阅读 AGENTS.md 和 docs/aurora-storefront-development-plan.md，规划任务 A01。
先核查当前代码及依赖任务的实际状态，再给出修改落点、实施步骤、测试用例和验证命令。
本次只规划 A01 及必要衔接，不修改文件，不实施其他任务。
```

**实施已确认的任务：**

```text
请实施刚才确认的 A01 计划，严格遵守 AGENTS.md 与开发计划中的边界约束。
完成后运行对应验证命令并清理构建产物，交付时汇报改动范围、验证结果与剩余事项。
未经明确指令不要自行 commit 或 push。
```

---

## 1. 交付目标与需求核对表

以 `https://card.danew.cc/` 实测结构为蓝本，在当前仓库中以**独立模板 `aurora` + 模块化增值能力**完整落地：

| 目标站特性 | 本项目落地方案 | 对应任务 |
| --- | --- | --- |
| 独立店面风格，不改旧模板 | 新增第 4 套模板 `aurora`（`frontend/user/src/templates/aurora/`），支持后台全局切换与 `?template=aurora` 本地预览 | A01 |
| 浅/深色双主题、靛紫渐变、磨砂吸顶顶栏、深海蓝 Footer + 渐变 CTA | `aurora.css` 独立设计令牌 + `AuroraLayout.vue` 全局外壳（浅色 `#f4f6fb` / 深色 `#0b1020` / 网格径向遮罩） | A02 |
| 首次访问欢迎弹窗 + 右下悬浮客服胶囊 + 右侧悬浮推广标签 | 全局壳层内建组件，支持「今日不再提示 / 不再提示」、二维码弹窗、一键复制联系账号 | A02、A06 |
| 首页左右分栏 Hero + 右侧「热门会员套餐价目表」多区矩阵 | 左侧搜索/热词/4 项信任徽章/开票与须知引导；右侧多服务 Tab、多地区列、订阅/点数折叠分组、自动标绿「最低」价、点击价格直接下单 | A03、A06 |
| 首页「业务一览」Bento 卡片栏（含深色高亮推广卡） | 自动聚合分类商品数与起步价 + 可配置重点深色推广卡（外链或站内业务） | A03、A06 |
| 5 列增强版多 SKU 商品卡（卡片内嵌前 4 个 SKU 价格 + `+N 个规格`） | 直接复用 `/api/v1/public/products` 返回的 `skus`；单规格商品展示特性卖点勾选条；点击「购买」打开快速购买弹窗 | A03、A04 |
| 商品列表页（搜索 Hero + 带数量角标分类胶囊 + 5 列网格） | `aurora/Products.vue`，复用现有筛选、搜索与分页逻辑 | A04 |
| 商品详情页（2 栏布局 + 教程引导条 + 多列规格网格 + 保障条） | `aurora/ProductDetail.vue`，无缝兼容普通多 SKU、Kafuda 直充与 Quefa 直充的「套餐/点数分组 + 价格升序」规格选择 | A04 |
| 结算、支付、游客查单、订单详情与直充交付页 | 统一 Aurora 卡片、步骤条与右侧吸顶汇总；完整保留 Kafuda / Quefa 白标交付页及管理员协助操作能力 | A05 |
| 后台可视化配置首页运营位、弹窗、客服与推广卡 | 扩展站点 `site` 设置 JSON（`aurora_config`），后台 `Settings.vue` 增加分组表单，无需数据库迁移 | A06 |
| 交互式视频教程页（`/tutorials/:slug`） | 播放器 + 章节列表 + 已看进度 + 倍速 + 图文时间戳跳转（`▶ 0:15`）+ 一键复制链接 + FAQ 折叠，并与商品详情联动 | A07 |
| 结账开票 + 可配置附加费（默认 10%）+ `/invoice` 计算器页 | 后端订单模型与计价链路扩展（资金路径严格单测）+ 前台结算开票表单 + 独立 `/invoice` 费用试算器与购买须知 `#notes` | A08、A09 |
| 接码专区（`/sms`） | 独立后端模块 `internal/modules/smsverify`（对接上游 API、取号轮询、2 分钟超时自动退款）+ 前台三步选服务→选国家→下单收码 | A10–A12 |

---

## 2. 架构边界与仓库硬约束

执行 A01–A12 时必须遵守以下硬性规则（均由测试或 CI 强制校验）：

1. **后端分层测试（`internal/architecture/`）**：
   - 仅模块的 `infrastructure/gormstore` 可导入 GORM；`application` 不得导入 Gin / asynq。
   - 跨模块交互必须经对方 `contract/`，禁止导入其他模块内部包。
   - `internal/modules/order/transport/http/` 受 `order_handler_structure_test.go` 的 **7 文件上限**约束，新增订单开票接口或字段时不得在该目录新增 `.go` 文件。
   - `internal/modules/smsverify/` 须按标准模块化单体目录 `{domain,application,infrastructure,transport,contract}` 组织，装配放在 `internal/bootstrap/smsverify/`。
2. **SQLite 并发与事务约束**：
   - SQLite 写连接运行在 `MaxOpenConns=1`，事务闭包内禁止触碰全局 DB 或调用会自查库的 service，所需配置（如开票费率、接码上游配置）必须在开启事务前读好传入。
   - **严禁在数据库事务内发起外部 HTTP 请求**（包括接码上游取号/查码/退号、支付网关等）；外部请求放在事务外执行并保证幂等与状态恢复。
   - 所有新增 SQL / GORM 模型须同时兼容 SQLite 与 PostgreSQL。
3. **后台 RBAC 覆盖（`internal/app/httpserver/rbac_coverage_test.go`）**：
   - 新增任何 `/api/v1/admin/...` 路由（如开票管理、教程配置、接码上游配置与订单管理）时，必须同步更新 `internal/authz/bootstrap.go` 的 `BuiltinRoleSeeds()` 并按职责归入对应角色（如 `finance` / `support` / `integration` / `system_admin`）。
4. **前端硬性约束**：
   - 所有用户可见文案禁止硬编码，三语（`zh-CN`、`zh-TW`、`en-US`）同步补齐：
     - 前台：`frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`
     - 后台：`frontend/admin/src/i18n/index.ts`
   - 前台三语文案与组件**严禁出现上游供应商标识**（`kafuda`、`quefa`、`tibo.ink`，以及接码上游域名/品牌名），受 `directPurchase.test.ts` 与 `hostedRecharge.test.ts` 保护。
   - 后台运行时路径遵循 `adminUrl()`，vue-router 跳转不手动拼 `/admin` 前缀。
   - 包管理器统一使用 `pnpm 10.34.3`（`cd frontend/user` 或 `cd frontend/admin` 后执行，禁用 `pnpm --dir`）。
5. **资金与安全底线**：
   - 开票附加费（A08）和接码扣款/退款（A11）属于核心资金路径，全部由服务端以 `shopspring/decimal` 精确计算并落库校验，禁止信任前端传入金额；必须覆盖优惠券、促销、批发价、会员价、余额组合支付、支付手续费与退款的单元测试和集成测试。
   - 上游密钥（接码 API Key 等）使用 `app.secret_key` AES-256-GCM 加密存储，接口回显脱敏，日志严禁打印明文凭据。

---

## 3. 现有能力盘点与复用映射

| 能力 | 当前仓库现状 | Aurora 计划中的处理方式 |
| --- | --- | --- |
| 多模板机制 | [registry.ts](file:///d:/codes/dev/dujiao-next-kafuda/frontend/user/src/templates/registry.ts)、[App.vue](file:///d:/codes/dev/dujiao-next-kafuda/frontend/user/src/App.vue)、[router/index.ts](file:///d:/codes/dev/dujiao-next-kafuda/frontend/user/src/router/index.ts) 已支持 `classic` / `vault` / `atelier` 按需动态加载与缺页回退 | 直接扩展 `StorefrontTemplate` 加入 `'aurora'`，新增 `AuroraLayout` 异步外壳 |
| 商品列表含 SKU | `/api/v1/public/products` 已返回商品的 `skus`（`AtelierProductCard.vue` 已在读取） | **零后端改动**即可构建首页多区价目矩阵与 5 列内嵌 SKU 商品卡 |
| 直充规格分组与排序 | `frontend/user/src/utils/directPurchase.ts`、`HostedRechargeSkuPicker.vue`、`ProductDetail.vue` 已实现 Kafuda / Quefa 套餐与点数分离及按价格升序 | `aurora/ProductDetail.vue` 与首页价目矩阵直接复用这套规格工具函数，避免重复造轮子 |
| 快速购买弹窗 | [ProductQuickBuy.vue](file:///d:/codes/dev/dujiao-next-kafuda/frontend/user/src/components/ProductQuickBuy.vue) 已具备多 SKU 选择、库存、数量、加购与立即购买能力 | 阶段一直接复用或基于同一业务逻辑提供 Aurora 风格弹窗，并支持从价目矩阵传入 `initialSkuId` 预选规格 |
| 直充交付与管理员代操作 | `DirectOrderAuthorization.vue`、`HostedRechargePanel.vue`（已白标）、`adminAssistOrderAPI` 均已就绪 | `aurora/OrderDetail.vue` 与 `aurora/GuestOrderDetail.vue` 直接挂载现有交付组件并保持管理员直达协助逻辑 |
| 公告 / 文章 / 关于 / 条款 | `/api/v1/public/posts`（`blog` / `notice`）、`site.about`、`site.contact` 已存在 | 首页「最新动态」、`/notice`、`/blog/:slug`、`/about` 直接复用现有接口 |
| 站点模板与运营配置 | [site_normalize.go](file:///d:/codes/dev/dujiao-next-kafuda/internal/modules/settings/application/site_normalize.go)、[Settings.vue](file:///d:/codes/dev/dujiao-next-kafuda/frontend/admin/src/views/admin/Settings.vue) 维护 `site` JSON | A01 放行 `aurora`；A06 在 `site` JSON 下新增 `aurora_config` 子对象，无需改表 |
| 订单与结算计价 | [order_service.go](file:///d:/codes/dev/dujiao-next-kafuda/internal/modules/order/application/order_service.go)、[amount.go](file:///d:/codes/dev/dujiao-next-kafuda/internal/modules/order/application/amount.go)、[order.go](file:///d:/codes/dev/dujiao-next-kafuda/internal/modules/order/domain/order.go) | A08 在订单模型、预览、创建、支付和退款链路中增加开票字段与附加费核算 |
| 接码专区 | 当前无对应模块 | A10–A12 按标准模块化单体新建 `internal/modules/smsverify/` 与前台 `/sms` |

---

## 4. 关键数据模型、配置结构与接口设计

### 4.1 站点运营配置（`site.aurora_config`，A06）

存于现有 `settings` 表的 `site` JSON 内（无表迁移，未配置时前端按安全默认值降级展示）：

```json
{
  "aurora_config": {
    "hero": {
      "badge": { "zh-CN": "正价直充", "zh-TW": "正價直充", "en-US": "Direct Store" },
      "title": { "zh-CN": "AI 会员正价开通", "zh-TW": "AI 會員正價開通", "en-US": "Official AI Plans" },
      "highlight": { "zh-CN": "正价开通", "zh-TW": "正價開通", "en-US": "Official" },
      "subtitle": { "zh-CN": "...", "zh-TW": "...", "en-US": "..." },
      "trust_badges": [
        { "icon": "shield", "label": { "zh-CN": "正价开通", "zh-TW": "正價開通", "en-US": "Official" } }
      ],
      "hot_category_slugs": ["gpt", "grok", "tg-premium"]
    },
    "pricing_matrix": {
      "enabled": true,
      "title": { "zh-CN": "热门会员套餐价目表", "zh-TW": "熱門會員方案價目表", "en-US": "Popular Plan Pricing" },
      "tabs": [
        {
          "key": "oai",
          "label": { "zh-CN": "OAI 套餐", "zh-TW": "OAI 方案", "en-US": "OAI Plans" },
          "category_slug": "gpt",
          "regions": ["US", "PH", "CL"],
          "collapsible_credit_group": true
        }
      ]
    },
    "bento_spotlight": {
      "enabled": false,
      "badge": { "zh-CN": "新", "zh-TW": "新", "en-US": "New" },
      "title": { "zh-CN": "...", "zh-TW": "...", "en-US": "..." },
      "href": "",
      "external": true,
      "tiers": [],
      "tags": []
    },
    "welcome_modal": {
      "enabled": false,
      "version": "2026-12",
      "title": { "zh-CN": "", "zh-TW": "", "en-US": "" },
      "content_markdown": { "zh-CN": "", "zh-TW": "", "en-US": "" },
      "cta_label": { "zh-CN": "", "zh-TW": "", "en-US": "" },
      "cta_href": ""
    },
    "floating_support": {
      "enabled": true,
      "label": { "zh-CN": "联系客服", "zh-TW": "聯繫客服", "en-US": "Support" },
      "qr_image_url": "",
      "account_label": { "zh-CN": "客服群号", "zh-TW": "客服群號", "en-US": "Group ID" },
      "account_value": "",
      "action_label": { "zh-CN": "立即联系", "zh-TW": "立即聯繫", "en-US": "Contact" },
      "action_url": ""
    },
    "edge_promo_tab": {
      "enabled": false,
      "label": { "zh-CN": "", "zh-TW": "", "en-US": "" },
      "href": ""
    },
    "footer_cta": {
      "enabled": true,
      "title": { "zh-CN": "需要开具发票？", "zh-TW": "需要開立發票？", "en-US": "Need an invoice?" },
      "subtitle": { "zh-CN": "", "zh-TW": "", "en-US": "" },
      "primary_href": "/invoice",
      "secondary_href": "/about"
    },
    "product_tutorial_links": [
      {
        "category_slug": "gpt",
        "tutorial_slug": "chatgpt-plus-redeem",
        "banner_title": { "zh-CN": "首次购买？看兑换教程", "zh-TW": "首次購買？看兌換教學", "en-US": "First time? Watch guide" },
        "duration": "2:59"
      }
    ]
  }
}
```

### 4.2 交互式视频教程数据结构（A07）

- 后台可存储于 `settings` 命名空间 `tutorials`（或独立轻量表 `storefront_tutorials`，按 A07 评审定案，优先独立表便于按 `slug` 索引和增删改查）：
  - 字段：`id`、`slug`（唯一）、`title_json`、`summary_json`、`video_url`（校验 `https://` 或站内 `/uploads/`）、`poster_url`、`chapters_json`（`[{ title_json, start_seconds, duration_label }]`）、`steps_json`（`[{ title_json, body_json, timestamp_seconds, copy_value }]`）、`faqs_json`（`[{ q_json, a_json }]`）、`is_published`、`sort_order`。
- 公开接口：`GET /api/v1/public/tutorials/:slug`（仅返回已发布教程）。
- 后台接口：`GET/POST/PUT/DELETE /api/v1/admin/tutorials...`（归入 `operations` 角色）。

### 4.3 结账开票与附加费计价模型（A08–A09）

- **站点开票配置（存于 `site.invoice_config`）**：
  - `enabled`（默认 `false`）
  - `surcharge_rate_percent`（`decimal`，默认 `10.00`，范围 `0–100`）
  - `min_amount`（可选起开金额，默认 `0`）
  - `rules_json` / `notes_json`（三语规则与购买须知文案）
- **订单表 `orders` 新增向后兼容字段**（均有默认值或可空，零破坏性）：
  - `invoice_requested`（`bool`, `not null; default:false`）
  - `invoice_fee_rate_percent`（`decimal(6,2)`, `not null; default:0`）
  - `invoice_fee_amount`（`decimal(20,2)`, `not null; default:0`）
  - `invoice_info_json`（`json`：`{ title, tax_no, email, remark }`）
  - `invoice_status`（`varchar(20)`, `default:''`，枚举：`pending` / `issued` / `voided`）
- **服务端计价口径**（须在 A08 评审确认后固化为单测）：
  - 商品净应付 = `max(0, 原价 - 优惠券 - 活动促销 - 批发/会员折扣)`。
  - 若 `invoice_requested == true` 且站点已开启开票：
    - `invoice_fee_amount = round2(商品净应付 × invoice_fee_rate_percent / 100)`
    - `order.total_amount = 商品净应付 + invoice_fee_amount`（开票总额即 `order.total_amount`，支付通道手续费基于最终在线应付金额按现有公式计算）。
  - 余额抵扣与在线支付按 `order.total_amount` 正常拆分；整单退款时 `invoice_fee_amount` 一并纳入可退口径（或按第 6 节确认的业务规则执行）。
  - **直充成本底线保护**：Quefa / Kafuda 的成本底线校验仍基于**不含开票附加费的商品净应付**，避免附加费掩盖商品亏本销售。

### 4.4 接码专区模块架构（`internal/modules/smsverify/`，A10–A12）

- **模块目录**：
  - `domain/`：`Setting`（加密配置）、`CatalogCache`（服务与国家定价缓存）、`ActivationOrder`（接码订单：用户/游客归属、服务码、国家码、分配手机号、短信码、费用、上游 ID、状态机 `pending_payment -> waiting_code -> received / cancelled / expired / refunded`、2 分钟截止时间 `cancel_after_at` / `expires_at`）。
  - `application/`：`ConfigService`、`CatalogService`、`OrderService`（创建、扣款、查码、取消并退款）。
  - `infrastructure/gormstore/`：GORM 持久化实现。
  - `infrastructure/provider/`：可插拔上游适配器接口 `ProviderGateway`（按第 6 节确认的上游实现，如 SMS-Activate / 5SIM / 自定义上游）。
  - `transport/http/`：公开目录查询、用户下单/轮询/取消、后台配置与订单管理接口。
  - `contract/`：对外暴露给 `wallet` / `payment` / `jobs` 的契约。
- **关键路由**：
  - 前台公开：`GET /api/v1/public/sms/services`、`GET /api/v1/public/sms/countries?service=...`
  - 用户接口（需登录，防恶意刷号）：`POST /api/v1/sms/orders`、`GET /api/v1/sms/orders`、`GET /api/v1/sms/orders/:order_no`、`POST /api/v1/sms/orders/:order_no/cancel`
  - 后台接口：`GET/PUT /api/v1/admin/sms/config`、`POST /api/v1/admin/sms/config/test`、`POST /api/v1/admin/sms/catalog/sync`、`GET /api/v1/admin/sms/orders`、`POST /api/v1/admin/sms/orders/:id/refund`（归入 `integration` / `support` / `finance`）。

---

## 5. 分阶段任务卡（A01–A12）

### Phase 1：Aurora 独立店面模板核心

#### A01：Aurora 模板注册、路由外壳分发与后台切换
- **目标**：在不改变 `classic` / `vault` / `atelier` 的前提下，打通 `aurora` 模板从后端配置、后台切换到前台加载的完整骨架。
- **依赖**：无。
- **主要修改落点**：
  - `internal/constants/constants.go`：新增 `StorefrontTemplateAurora = "aurora"`。
  - `internal/modules/settings/application/site_normalize.go` 及 `site_normalize_test.go`：支持归一化 `"aurora"`。
  - `frontend/admin/src/views/admin/Settings.vue`、`frontend/admin/src/i18n/index.ts`：新增第 4 张模板选择卡片与三语说明。
  - `frontend/user/src/templates/registry.ts`、`frontend/user/src/App.vue`：注册 `'aurora'`、`import.meta.glob('./aurora/**/*.vue')` 及异步加载 `AuroraLayout.vue`。
  - `frontend/user/src/templates/aurora/layout/AuroraLayout.vue`（初版骨架）。
- **验收标准**：
  - 后台可保存并回显 `storefront_template = "aurora"`；前台 `?template=aurora` 与全局配置切换生效；未覆写页面自动回退 `classic` 渲染；`classic` / `vault` / `atelier` 无回归。

#### A02：Aurora 视觉设计系统、双色主题与全局布局壳
- **目标**：完整建立 Aurora 视觉语言（浅色/深色双主题）与全站通用外壳组件。
- **依赖**：A01。
- **主要修改落点**：
  - `frontend/user/src/templates/aurora/styles/aurora.css`：浅/深色变量（`.aurora-scope` / `.dark .aurora-scope`）、网格径向遮罩、卡片/胶囊/阴影与滚动动效。
  - `frontend/user/src/templates/aurora/layout/AuroraLayout.vue`：吸顶磨砂顶栏（Logo、动态导航、搜索、查单、主题切换、三语切换、购物车、登录/用户入口；移动端汉堡抽屉）、全站底部渐变 CTA 卡片 + 深海蓝 4 列 Footer。
  - `frontend/user/src/templates/aurora/components/AuroraFloatingSupport.vue`：右下角悬浮客服胶囊与弹窗（二维码、联系账号一键复制、外链跳转）。
  - `frontend/user/src/templates/aurora/components/AuroraWelcomeModal.vue`：首次访问欢迎弹窗（`今日不再提示` / `不再提示` / `关闭`，按版本号存 `localStorage`）。
  - `frontend/user/src/templates/aurora/components/AuroraEdgePromoTab.vue`：桌面端右侧贴边悬浮推广标签（移动端隐藏）。
  - `frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`：补齐 `aurora.*` 三语文案（严格白标）。
- **验收标准**：
  - 桌面端（1440px）与移动端（390px）下浅色/深色切换视觉对比度清晰，无横向滚动条；欢迎弹窗免打扰策略重启刷新后生效；客服复制按钮可用。

#### A03：首页高转化结构（Hero / 多区价目矩阵 / Bento / 5 列 SKU 卡 / 动态）
- **目标**：完整实现 `aurora/Home.vue` 五大核心转化模块。
- **依赖**：A02。
- **主要修改落点**：
  - `frontend/user/src/templates/aurora/Home.vue`
  - `frontend/user/src/templates/aurora/components/AuroraPricingMatrix.vue`：
    - 多服务 Tab 切换、多地区列展示、套餐与点数分组（点数区支持「还有 N 项 · 展开/收起」）。
    - 每行自动计算并高亮最低价（桌面端带绿色 `最低` 徽标，移动端简洁绿胶囊）。
    - 点击价格单元格直接触发该 SKU 的快速购买或跳转商品页并预选该 SKU。
  - `frontend/user/src/templates/aurora/components/AuroraBentoOverview.vue`：分类聚合卡片（商品数 + 最低价 + 标签）+ 可选深色重点推广卡。
  - `frontend/user/src/templates/aurora/components/AuroraProductCard.vue`：
    - 5 列网格卡片，顶部居中商品图、分类/关键词标签、标题。
    - 多 SKU 商品内嵌最多 4 行可点击规格价 + `+N 个规格`；单 SKU 展示特性卖点列表。
    - 交付方式与库存条、起步价与「购买」按钮。
  - `frontend/user/src/templates/aurora/utils/pricingMatrix.ts` 及对应单元测试（提取纯函数，覆盖跨地区最低价计算、套餐/点数分组、无货排除）。
- **验收标准**：
  - 现有普通商品、Kafuda Direct、Quefa Hosted 商品在首页价目表与商品卡中正确展示价格、库存与直购跳转；单测覆盖所有价格与最低价边界。

#### A04：商品列表、快速购买弹窗与商品详情页
- **目标**：完成浏览与选规格购买闭环，完全兼容直充商品与普通多 SKU 商品。
- **依赖**：A02、A03。
- **主要修改落点**：
  - `frontend/user/src/templates/aurora/Products.vue`：顶部搜索 Hero、带数量角标的分类胶囊筛选栏、5 列 `AuroraProductCard` 网格与分页。
  - `frontend/user/src/templates/aurora/components/AuroraQuickBuy.vue`（或扩展复用 `ProductQuickBuy.vue`）：支持传入预选 `initialSkuId`，展示交付徽标、实时规格价、库存、数量步进器、加购与立即购买；直充商品自动遵守单件直购限制。
  - `frontend/user/src/templates/aurora/ProductDetail.vue`：
    - 面包屑 + 2 栏 Hero（左大图、右购买面板）。
    - 状态胶囊（库存、交付方式、会员/游客可购）、价格区、上下文教程横幅（点击跳教程页/文章）、多列 SKU 网格（直充商品直接复用套餐/点数分离与按价升序逻辑）、数量步进器、立即购买/加购、即时交付保障条、富文本详情。
- **验收标准**：
  - 从首页价目矩阵、商品卡内嵌 SKU、商品列表页进入购买均准确锁定对应 SKU；Kafuda / Quefa 直充商品保留单件限制与套餐/点数分组排序。

#### A05：购物链路、查单、直充交付页与次级页面覆写
- **目标**：统一整站购物与售后交付视觉，确保所有业务链路在 `aurora` 模板下零回归。
- **依赖**：A02、A04。
- **主要修改落点**：
  - `frontend/user/src/templates/aurora/Cart.vue`（3 步进度条 + 列表/空态）
  - `frontend/user/src/templates/aurora/Checkout.vue`（2 步进度条 + 左表单右吸顶汇总 + 游客/登录切换 + 优惠券 + 支付渠道费率展示）
  - `frontend/user/src/templates/aurora/Payment.vue`
  - `frontend/user/src/templates/aurora/OrderDetail.vue`、`GuestOrders.vue`、`GuestOrderDetail.vue`、`RechargeOrderDetail.vue`（挂载 `DirectOrderAuthorization.vue` 与白标 `HostedRechargePanel.vue`，完整保留管理员交付页协助入口与 404 回退逻辑）
  - `frontend/user/src/templates/aurora/Notice.vue`、`Blog.vue`、`BlogDetail.vue`、`About.vue`、`Legal.vue`、`PersonalCenter.vue`、`NotFound.vue`、`auth/*.vue`
- **验收标准**：
  - 覆盖普通卡密、人工交付、Kafuda 直充、Quefa 直充、游客下单查单、管理员代操作交付页的全链路测试，全部通过且无任何上游品牌泄露。

---

### Phase 2：后台可视化配置与互动教程

#### A06：后台可视化店面运营配置（`aurora_config`）
- **目标**：让站长无需改代码即可在后台维护 Aurora 首页 Hero、价目矩阵、欢迎弹窗、悬浮客服、推广卡、页脚 CTA 与教程关联。
- **依赖**：A02、A03。
- **主要修改落点**：
  - `internal/modules/settings/application/site_normalize.go` 及测试：新增 `normalizeAuroraConfig`（严格校验 URL 协议 `https://` 或站内 `/` 路径、限制数组长度、归一化三语字段、防 XSS）。
  - `frontend/admin/src/views/admin/Settings.vue`（或拆分子组件 `AuroraTemplateSettings.vue`）：仅在选中 `aurora` 模板或展开「Aurora 模板配置」面板时展示配置表单，支持图片上传复用 `MediaPicker`。
  - `frontend/user/src/templates/aurora/` 各组件：改为优先读取 `appStore.config?.aurora_config`，缺省回退默认展示。
- **验收标准**：
  - 后台保存配置后前台刷新即生效；非法 URL（如 `javascript:`）被后端拒绝；未配置时模板仍优雅展示，不报错。

#### A07：交互式视频教程页（`/tutorials/:slug`）与商品页联动
- **目标**：提供带章节进度、倍速、图文时间戳跳转与 FAQ 的互动教程页，降低直充与卡密兑换售后成本。
- **依赖**：A02、A06。
- **主要修改落点**：
  - 后端：教程存储与接口（`GET /api/v1/public/tutorials/:slug` 与 `/api/v1/admin/tutorials...`），同步更新 `internal/authz/bootstrap.go`（`operations` 角色）及 RBAC 覆盖测试。
  - 后台：教程管理页面（新增/编辑/排序/发布、章节时间戳与 FAQ 编辑，三语文案）。
  - 前台：
    - `frontend/user/src/router/index.ts` 新增 `/tutorials/:slug` 路由（使用 `templateView('TutorialDetail', ...)`，保证多模板可用）。
    - `frontend/user/src/templates/aurora/TutorialDetail.vue`（及默认回退页）：HTML5 `<video>` 播放器（或安全白名单嵌入）、右侧章节列表 + 已看计数（`localStorage` 持久化）、倍速切换（`1× / 1.25× / 1.5× / 2×`）、步骤卡片带 `▶ mm:ss` 跳转按钮（同步 URL `#t=秒数`）、内联一键复制链接、2 列 FAQ 折叠与客服 CTA。
    - 商品详情页根据 `product_tutorial_links` 自动展示上下文教程引导横幅。
- **验收标准**：
  - 点击步骤时间戳或带 `#t=15` 打开页面自动定位到 15 秒播放；章节观看进度正确统计；后台未发布教程前台返回 404。

---

### Phase 3：结账开票与费用计算器

#### A08：后端订单开票模型、附加费计价与后台管理
- **目标**：以服务端为唯一金额真相源，安全实现订单开票申请、附加费计算、支付对账与后台开票管理。
- **依赖**：A05。
- **主要修改落点**：
  - `internal/modules/settings/application/site_normalize.go`：新增 `invoice_config`（开关、费率 `0–100`、起开金额、三语说明）。
  - `internal/modules/order/domain/order.go`：新增 `InvoiceRequested`、`InvoiceFeeRatePercent`、`InvoiceFeeAmount`、`InvoiceInfoJSON`、`InvoiceStatus`（均向后兼容，自动迁移）。
  - `internal/modules/order/application/order_service.go` & `amount.go`：
    - `PreviewOrder` / `CreateOrder`（会员与游客）接收 `invoice_requested` 与 `invoice_info`（必填校验：抬头与合法邮箱；开启开关校验）。
    - 在商品折后净额基础上按 `decimal` 精确计算 `invoice_fee_amount` 并计入 `total_amount`；直充成本底线仍按不含开票费的商品净额校验。
    - 确认退款逻辑（`internal/modules/order/application/refund/`）对开票附加费的处理口径并补全单测。
  - `internal/modules/order/transport/http/`（严守 7 文件上限）：扩展预览/下单请求 DTO、订单详情响应，以及后台更新开票状态接口（`PATCH /api/v1/admin/orders/:id/invoice-status`，同步更新 RBAC `finance` 角色）。
  - `frontend/admin/src/views/admin/components/OrderDetailDialog.vue` & `Settings.vue`：后台展示开票抬头/税号/邮箱/备注、附加费明细，支持标记「已开票 / 已作废」及配置开票费率。
- **验收标准**：
  - SQLite 与 PostgreSQL 迁移兼容；单测完整覆盖：普通/直充/游客/余额+在线混合/优惠券/批发价/手续费/退款与非法输入拦截；未开启开票开关时提交 `invoice_requested=true` 被拒绝。

#### A09：前台结算开票表单与 `/invoice` 发票计算器页
- **目标**：提供与目标站一致的结算开票体验与独立费用试算页。
- **依赖**：A05、A08。
- **主要修改落点**：
  - `frontend/user/src/templates/aurora/Checkout.vue`（及经典结算按需复用）：站点开启开票时展示「开票信息」卡片；勾选后展开 `发票抬头 *`、`税号`、`收票邮箱 *`、`备注`，调用后端 `preview` 实时刷新「开票附加费」与右侧应付总额，下单时随表单提交。
  - `frontend/user/src/templates/aurora/Invoice.vue`（路由 `/invoice`，使用 `templateView`）：
    - 顶部 Hero + 费率亮点卡片（动态读取 `invoice_config.surcharge_rate_percent`）。
    - **交互式发票计算器**：金额输入 + 快捷金额预设胶囊 + 实时展示「商品金额 + 开票附加费 + 预估支付通道手续费 = 合计」与参考表。
    - 6 卡片开票规则、4 步开票流程、锚点 `#notes` 完整购买须知。
  - `OrderDetail.vue` / `GuestOrderDetail.vue`：已申请开票的订单展示开票状态与脱敏开票信息。
- **验收标准**：
  - 勾选/取消开票实时与后端 preview 金额一致；禁用开票时入口自动隐藏；`/invoice#notes` 锚点平滑定位；三语文案完整。

---

### Phase 4：接码专区独立业务模块

#### A10：接码上游接入、领域模型与独立后端模块骨架
- **目标**：建立解耦的 `smsverify` 模块，打通上游配置、加密存储、目录同步与后台管理。
- **依赖**：A01 及第 6 节上游选型确认。
- **主要修改落点**：
  - 新建 `internal/modules/smsverify/{domain,application,infrastructure/gormstore,infrastructure/provider,transport/http,contract}`。
  - 新建 `internal/bootstrap/smsverify/` 并在 `internal/app/container/`、`internal/bootstrap/database/migrations/registry.go`、`internal/app/httpserver/routes_*.go` 完成装配。
  - `internal/authz/bootstrap.go`：补齐接码配置/目录/订单管理 RBAC 规则（`integration` / `support` / `finance`）。
  - 后台新增「对接管理 → 接码服务」配置页（上游密钥、加价比例/最低售价、服务与国家白名单、连接测试、目录同步、接码订单列表与人工退款）。
- **验收标准**：
  - `internal/architecture/` 分层测试全过；上游密钥 AES-256-GCM 加密入库不回显；连接测试与目录同步通过模拟上游集成测试。

#### A11：接码下单扣款、验证码轮询与超时自动退款
- **目标**：实现资金安全、并发幂等的接码全生命周期。
- **依赖**：A10。
- **主要修改落点**：
  - `internal/modules/smsverify/application/order_service.go`：
    - 强制登录购买 + 限流防护。
    - 事务外先读配置，事务内按本地定价比对并原子扣减钱包余额（或创建在线支付单后在支付回调触发取号），提交后再调上游取号接口。
    - 取号失败立即走独立事务原路退回钱包余额；成功则记录 `upstream_activation_id`、`phone_number`、`cancel_after_at`（默认 2 分钟）与 `expires_at`（如 15–20 分钟），投递 Asynq 轮询任务。
  - `internal/app/jobs/consumer/`：新增接码状态轮询消费者，收到短信自动落库完结；超时未收码或用户满 2 分钟主动点击取消时，先通知上游取消再以幂等唯一键退回钱包余额（禁止重复退款）。
- **验收标准**：
  - SQLite（`MaxOpenConns=1`）与 PostgreSQL 并发压测无死锁、无双退；收码与取消并发竞态下状态机严格单调；Worker 重启后在途接码单自动恢复轮询。

#### A12：接码专区前台三步页（`/sms`）与全站回归验收
- **目标**：完成 `/sms` 前台三步交互页并对 A01–A12 全站功能做端到端回归验收。
- **依赖**：A02、A10、A11。
- **主要修改落点**：
  - `frontend/user/src/router/index.ts`：新增 `/sms` 路由（`templateView('SmsVerify', ...)`；后台未启用接码时隐藏导航入口并在页面提示暂未开放）。
  - `frontend/user/src/templates/aurora/SmsVerify.vue`：
    - ① 选择服务（可搜索服务列表，展示最低价与总库存）。
    - ② 选择国家（可搜索国家网格，展示单价与实时可用库存）。
    - ③ 确认并支付（吸顶汇总栏、登录校验、2 分钟未收码取消退款说明；下单后实时展示分配手机号一键复制、倒计时、验证码实时轮询、取消退款按钮及历史接码记录）。
  - 编写完整前后端单元测试与浏览器端到端回归用例。
- **验收标准**：
  - `/sms` 桌面端与移动端流程流畅；模拟上游收码、超时退款、用户 2 分钟后取消退款均验证通过；全站 `classic` / `vault` / `atelier` / `aurora` 回归无异常。

---

## 6. 待确认事项、外部依赖与上线灰度清单

实施到对应阶段前需与业务方确认以下决策（Phase 1 的 A01–A05 **无外部阻塞，可随时启动**）：

| 序号 | 所属阶段 | 待确认项 | 默认建议方案 |
| --- | --- | --- | --- |
| 1 | Phase 1（A03） | 首页「业务一览」深色重点推广卡是否默认关闭，还是指向站内某个直充商品/外部地址？ | 默认关闭，通过 A06 后台配置按需开启 |
| 2 | Phase 1（A03） | 首页「热门会员套餐价目表」初始展示哪几个分类、哪些地区列？ | 支持后台配置；默认自动读取直充/热门分类下的地区 SKU 并按价格升序 |
| 3 | Phase 2（A07） | 教程视频使用站内 `/uploads/`、对象存储直链还是第三方视频源？ | 默认支持站内 `/uploads/` 与白名单 `https://` MP4/HLS 直链 |
| 4 | Phase 3（A08） | 发生整单退款或部分退款时，10% 开票附加费是否随订单全额退还？已标记「已开票」的订单是否禁止自助退款？ | 未开票整单退款全额退还附加费；已开票订单需财务先作废发票再人工退款 |
| 5 | Phase 3（A08） | 开票附加费是否计入分销返利基数与优惠券门槛？ | **不计入**返利基数与优惠券满减门槛，仅商品净额参与返利与满减 |
| 6 | Phase 4（A10） | 接码模块具体对接哪家上游服务商（如 SMS-Activate / 5SIM / 自建池）及结算币种？ | 先抽象 `ProviderGateway` 接口与 mock 上游，拿到真实 API 文档后落地具体适配器 |
| 7 | Phase 4（A11） | 接码下单仅支持站内余额扣款，还是同时支持在线即时支付？ | 首期推荐**仅余额扣款**（收码失败/取消可秒退余额且避免通道手续费损耗），二期按需扩展在线支付 |
| 8 | 全站 | 分销子站是否允许切换 `aurora` 模板，还是首期仅主站可用？ | 模板本身兼容主站与分销站；接码与直充按现有主站租户策略隔离 |

---

## 7. 本地验收矩阵与交付前验证命令

### 7.1 关键业务验收矩阵

| 场景 | 覆盖任务 | 关键验证点 |
| --- | --- | --- |
| 模板切换与隔离 | A01–A05 | `classic` / `vault` / `atelier` 视觉与测试零回归；`aurora` 浅/深色、桌面/移动端正常；`?template=aurora` 与后台切换一致 |
| 首页转化与直购 | A03、A04 | 多区价目矩阵最低价标绿准确；点价格格子直达预选 SKU；5 列卡片内嵌 SKU 展示与 `+N 个规格` 准确 |
| 直充与白标兼容 | A04、A05 | Kafuda / Quefa 套餐与点数分组、价格升序、白标交付页、管理员代操作交付页在 `aurora` 下全部正常 |
| 运营配置与教程 | A06、A07 | 欢迎弹窗免打扰、悬浮客服复制、视频章节进度/倍速/`#t=` 跳转正常；非法 URL 被拦截 |
| 开票与资金对账 | A08、A09 | 附加费 `decimal` 精确计算；优惠券/余额/手续费/退款与成本底线校验全部通过；未开启开票拒绝提交 |
| 接码与并发安全 | A10–A12 | 取号失败秒退余额；2 分钟后取消与收到验证码并发互斥；Worker 重启恢复轮询；密钥加密不泄露 |

### 7.2 交付前必跑验证命令

按 [AGENTS.md](../AGENTS.md) 要求，每个任务交付前按改动范围执行，全部通过后清理构建产物（`frontend/*/dist/`、`internal/web/dist/`）：

```bash
# 1. Go 后端（涉及任何 .go 改动必跑）
gofmt -l $(git ls-files '*.go')
go vet ./...
go test ./...

# 2. 前台用户端（涉及 frontend/user/ 改动必跑）
cd frontend/user && pnpm run test && pnpm run build

# 3. 管理后台（涉及 frontend/admin/ 改动必跑）
cd frontend/admin && pnpm run test && pnpm run build
```
