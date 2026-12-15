# Spotlight 聚焦展台主题架构设计与开发计划

| 项目 | 内容 |
| --- | --- |
| 更新日期 | 2026-12-12 |
| 模板标识 | `spotlight`（聚焦展台，位于 `frontend/user/src/templates/spotlight/`） |
| 视觉基线 | 基于 `https://pay4gpt.com/` 现有样式（`v0.2.48`）做体系化收敛与体验精修，保留极简留白画布、双色主题与金属银行卡 SKU 展台优势 |
| 核心目标 | 1) 路由彻底成体系并与官方默认主题 100% 统一；2) 菜单与选品引导在 2 个到数十个商品规模下均清晰直观；3) 彻底消除累赘与重复信息展示；4) 商品详细信息与文章按需渐进披露，不再一次性铺满商品购买页 |
| 整体状态 | 已完成现状实测诊断与完整设计方案；待按 `S01`–`S08` 分阶段实施 |
| 原始依据 | 仓库分支 `kafuda`（`9ce2895c` / `v0.2.48`）代码现状及 `https://pay4gpt.com/` 桌面端 `1440×900`（浅/深色）与移动端 `390×844` 实测审计 |
| 使用入口 | 在新会话或 Plan 模式中指定任务编号（如 `S01`），先核查现状，再执行该任务卡 |
| 仓库约束 | [AGENTS.md](../AGENTS.md)、[README.md](../README.md) |

---

## 0. 任务选择与会话续接

### 0.1 使用约定

1. 指定任务编号（如 `S01`）时按对应任务卡实施；仅回复「继续」时按第 0.2 节依赖顺序推进下一项未完成任务。
2. 实施前先读取涉及文件的最新代码，沿真实调用链验证现状，不凭记忆或复选框直接修改。
3. **严格隔离其他模板**：`classic`（`frontend/user/src/views/*`）、`vault`、`atelier`、`aurora` 的视觉与交互保持原样；公共组件改动（如 `HostedRechargeSkuPicker.vue`、`adaptiveIcon.ts`、`router/index.ts`）必须向后兼容所有模板。
4. **保持既有业务与白标底线**：完整兼容普通卡密、人工交付、自动直充、托管直充、游客查单、会员中心、开票、接码专区、管理员代操作交付页及分销控制台；前台三语文案严禁出现上游供应商或参考站品牌词（`kafuda`、`quefa`、`tibo.ink`、`gptibo`、`小怪兽`）。
5. 每个任务完成后按第 8 节执行对应范围验证（Go `gofmt` / `go vet` / `go test`、前后台 `pnpm run test && pnpm run build`），清理 `dist/` 产物后再汇报；未经人工明确指令不自行 `commit` 或 `push`。

### 0.2 任务总览

| 完成 | 编号 | 阶段 | 任务 | 依赖 | 完成标志 |
| --- | --- | --- | --- | --- | --- |
| [ ] | S01 | Phase 1 路由与导航体系 | 路由体系收敛、状态同步与预加载防闪烁 | 无 | `/`、`/products/:slug`、`?sku=`、`?panel=`、`/product/:slug` 与 `/?product=` 全链路成体系；商品切换 `<16ms` 无白屏/无银卡闪动 |
| [ ] | S02 | Phase 1 路由与导航体系 | 全站一致的顶栏引导菜单、多商品导购浮层与分组抽屉 | S01 | 顶栏跨页保持一致的选品引导；支持 ≤5 商品直达与 >5 商品「全部商品 ▾」分类浮层；抽屉 4 分区且避让第三方客服挂件 |
| [ ] | S03 | Phase 2 去冗余与按需披露 | 商品详情「按需渐进披露」抽屉（`SpotlightDetailDrawer`） | S01 | 移除 `/products/:slug` 页底平铺的长文与相关文章；统一单一入口唤起侧滑/底抽（动态 Tab：说明/教程/指南），保留完整 SEO 与 JSON-LD |
| [ ] | S04 | Phase 2 去冗余与按需披露 | 零累赘购买卡与智能折叠规则 | S03 | 单 SKU 隐藏默认规格框；固定数量隐藏禁用步进器；单地区/单渠道折叠为行内标签；库存全卡去重至最多 1 处；清除合计区废话微文案 |
| [ ] | S05 | Phase 2 去冗余与按需披露 | 银行卡展台精修、图标对比度保护与移动端首屏优化 | S01、S04 | 卡面文案去重；彩色透明图标与卡片底色同色系冲突自动保护；分组规格分页替代 10 个无区分圆点；`390×844` 紧凑胶囊与顺手主 CTA |
| [ ] | S06 | Phase 3 目录与交易闭环 | 全部商品页与分类页重构（`/products`、`/categories/:slug`） | S02、S05 | 自动隐藏 0 商品空分类；缩略银行卡预览替代巨型图标块；分类面包屑清晰，点击卡片无缝进入对应 `/products/:slug` 展台 |
| [ ] | S07 | Phase 3 目录与交易闭环 | 交易闭环与自助页视觉统一（Cart / Payment / Order / Invoice / Tutorial） | S02 | 补齐未覆写高频页面的 Spotlight 极简视觉壳，保持直充授权交付、开票计算器、视频教程与管理员协助入口零回归 |
| [ ] | S08 | Phase 4 可配置化与验收 | 后台轻量化模板配置（`site.spotlight_config`）与全矩阵验收 | S02–S07 | 后台可选配置首推商品、顶栏精选顺序、购买卡承诺条与详情披露模式（零配置可开箱即用）；通过桌面/移动/双主题全链路验收 |

### 0.3 可复制的会话提示

**开始规划单个任务：**

```text
请阅读 AGENTS.md 和 docs/spotlight-storefront-development-plan.md，规划任务 S01。
先核查当前代码与依赖任务的实际状态，再给出修改落点、边界处理、测试用例和验证命令。
本次只规划 S01，不修改代码。
```

**实施已确认的任务：**

```text
请实施刚才确认的 S01 计划，严格遵守 AGENTS.md 与开发计划中的约束。
完成后运行验证命令并清理构建产物，汇报改动文件、测试结果与待确认项。
未经明确指令不要自行 commit 或 push。
```

---

## 1. 现状实测诊断（基于 `https://pay4gpt.com/` 现行样式）

### 1.1 必须保留的视觉与交互优势

实测 `https://pay4gpt.com/`（浅色/深色、`1440×900` 与 `390×844`）确认以下视觉资产表现优秀，后续改造需作为设计基石保留：

- **留白画廊画布**：浅色 `#f7f8fa` / 深色 `#0d0f14` 搭配柔和径向舞台光晕与 28px 悬浮圆角卡片，整体克制高级。
- **实体银行卡质感 SKU 展台**：`1.586:1` 比例、`-2.5deg` 轻倾悬浮、磨砂金属渐变、右半出血浮雕水印、实时规格名与价格（如 `Pro 5× / Monthly / ¥650 / 月`），让虚拟订阅具象可感。
- **规格级动态主题强调色**：每个 SKU 拥有独立金属色盘（墨玉绿 `Plus`、雾面藏蓝 `Pro 5×`、午夜紫钛 `Pro 20×`、尊享黑金 `Pro 50×` 等），并与右侧选中态 `--ui-accent` 同步联动。
- **全站单色图标明暗自适应**：`v-adaptive-icon` 离屏像素分类确保 ChatGPT 黑白矢量图在浅/深色下自动保持高对比度，且不误伤彩色透明图标与实色底徽章。

### 1.2 实测发现的 7 类核心问题（逐项对应改造目标）

| 序号 | 现状问题（`pay4gpt.com` 实测） | 用户体验影响 | 对应解决方案 | 任务 |
| --- | --- | --- | --- | --- |
| 1 | **商品详情一次性平铺在购买页下方**：`/products/chatgpt` 页底平铺整块 `详细信息` 与 3 张 `相关文章` 卡片；`/products/codex-sms` 页底平铺的 `详细信息` 只重复了一句副标题 | 破坏单屏直购的纯净感，页面被拖长，且短文案商品页底显得空洞冗余 | 商品页彻底回归**单屏聚焦购买**；详情/教程/相关文章全部收进**按需唤起的侧滑/底抽抽屉** | S03 |
| 2 | **单规格商品存在严重信息重复**：`Codex接码` 同时展示顶部 `库存紧张（剩 1）` + 仅 1 项的 `默认规格（剩余 1 件）` 单选框 + 置灰不可点的 `- [1] +` 数量步进器与 `每单最多 1 件` | 同一条「库存剩 1」信息重复说 3 遍；给用户提供无法点击的假控件 | 单 SKU 隐藏规格框；固定数量隐藏步进器；库存提示全卡去重至最多 1 处 | S04 |
| 3 | **单选项地区框占用大量空间**：`ChatGPT` 下 `Plus 1M` / `Pro 5x 1M` 仅有 1 个地区（`菲律宾` / `智利`）时，仍渲染完整带标题与大边框的 `选择地区` 选择区 | 占据约 110px 纵向空间，制造「看似可选、实则唯一」的决策负担 | 仅 1 个地区/渠道时折叠为紧凑行内标签；`≥ 2` 个选项时才展开网格选择 | S04 |
| 4 | **银行卡卡面重复文案 + 同色系图标隐身 + 10 个无区分圆点**：`Codex接码` 卡面上下重复两次 `增值服务`，且钴蓝图标叠在钴蓝卡片上几乎不可见；`ChatGPT` 页面四处重复 `ChatGPT` 标题，卡下 10 个小圆点无法区分订阅与点数 | 视觉辨识度受损，用户不知圆点对应哪个规格 | 卡面字段自动去重；图标与卡片同色系冲突自动保护；用「分组紧凑分页胶囊」替代一排 10 圆点并去掉卡下重复标题 | S05 |
| 5 | **顶栏中央菜单随页面变形 + `/products` 暴露 6 个空分类**：首页/商品页中央胶囊是 `[ChatGPT \| Codex接码]`，点进 `/products` 或 `/guest/orders` 后突然变成 `[首页 \| 全部商品 \| 开票服务]`；`/products` 上 8 个分类里 6 个是 `0` 商品 | 破坏用户空间心智模型，无法在任意页面快速选品，且容易点进空分类死胡同 | 建立**全站稳定的顶栏引导结构**（直达商品 + 探索浮层 + 服务入口）；隐藏 0 商品空分类 | S02、S06 |
| 6 | **首次加载与切换商品存在视觉闪断**：首页首屏短暂闪现灰银卡片与 `登录后购买 →` 后才水合为墨玉绿卡与 `确认订单 →`；切换商品时左侧展台空白或短暂错位 | 切品体验不跟手，显得卡顿 | 利用列表已返回的 `skus` 预水合 + 内存详情缓存 + 顶栏胶囊悬停/空闲预取，实现切品零闪烁 | S01 |
| 7 | **第三方悬浮客服挂件遮挡核心操作 + 移动端首屏纵深过长**：右下角 Tidio 挂件在桌面端压住 `确认订单 →` 与抽屉底部的 `切换主题`/`登录`；`390×844` 移动端双行高商品栏 + 卡片把价格和主按钮挤出首屏 | 关键按钮被遮挡或难以触达，降低转化 | 提高抽屉与浮层 `z-index`、预留底部安全区；移动端胶囊压成单行紧凑横滑条并优化首屏紧凑度 | S02、S05 |

---

## 2. 路由体系设计（全站唯一规范与状态机）

### 2.1 规范路由地图（Canonical Route Taxonomy）

全站路由严格遵循「**资源导向、与官方默认主题 100% 一致、向后兼容历史链接、无重复入口**」四大原则：

```mermaid
flowchart LR
    Home["/ (首页聚焦展台)"] --> Prod["/products/:slug (规范商品直购页)"]
    Prod -->|"按需触发 ?panel=details"| Drawer["详情 / 教程 / 指南抽屉"]
    Prod -->|"单件直购 / 结算"| Checkout["/checkout (极简两栏结算)"]
    Home -->|"全部商品 / 搜索"| Catalog["/products (商品目录)"]
    Catalog --> Cat["/categories/:slug (分类目录)"]
    Cat --> Prod
    Catalog --> Prod
    Checkout --> Pay["/pay (收银台)"]
    Pay --> Order["/orders/:order_no 或 /guest/orders/:order_no"]
    Home -->|"自助服务"| Tools["/invoice · /sms · /tutorials/:slug"]
    Home -->|"查单入口"| Orders["/me/orders 或 /guest/orders"]
```

| 路由域 | 规范路径 | Route Name | Spotlight 呈现组件 | URL 查询参数约定 | 兼容与重定向规则 |
| --- | --- | --- | --- | --- | --- |
| **首页展台** | `/` | `home` | `spotlight/Home.vue` | 保持根路径干净；支持 `?template=`、`?aff=` | `/?product=:slug` 自动 `router.replace` 规范化至 `/products/:slug`（保留 `sku` / `aff` / `template`） |
| **商品直购页** | `/products/:slug` | `product-detail` | `spotlight/Home.vue`（与 `/` 同实例复用，零重挂载） | `?sku=<id>`（预选指定 SKU）<br>`?panel=details\|tutorial\|guides`（直达打开对应详情抽屉 Tab） | `/product/:slug` 永久重定向至 `/products/:slug`（完整保留 query） |
| **全部商品** | `/products` | `products` | `spotlight/Products.vue` | `?search=<kw>` | 列表模式（`template_mode === 'list'`）保持与 `Home.vue` 委托兼容 |
| **分类目录** | `/categories/:slug` | `category-products` | `spotlight/Products.vue` | `?search=<kw>` | 分类不存在或无商品时展示明确空态与返回 `/products` 按钮 |
| **交易闭环** | `/cart`<br>`/checkout`<br>`/pay` | `cart` / `checkout` / `payment` | `spotlight/Cart.vue`（S07）<br>`spotlight/Checkout.vue`<br>`spotlight/Payment.vue`（S07） | 沿用现有 `guest`、`order_no`、`buy_now` 协议 | 无破坏性变更 |
| **订单与交付** | `/orders/:order_no`<br>`/guest/orders`<br>`/guest/orders/:order_no`<br>`/recharge-orders/:recharge_no` | 沿用现有命名 | `spotlight/GuestOrders.vue` 及 S07 统一交付页 | 沿用 `admin_assist` 等既有参数 | 顶栏「我的订单」按登录态自动指向 `/me/orders` 或 `/guest/orders` |
| **增值与教程** | `/invoice`<br>`/sms`<br>`/tutorials/:slug` | `invoice` / `sms-verify` / `tutorial-detail` | 复用既有业务 + S07 视觉统一 | `/invoice#notes`、`/tutorials/:slug#t=15` | 后台未开启对应模块时导航自动隐藏 |
| **内容与法务** | `/blog`、`/blog/:slug`<br>`/notice`、`/about`<br>`/terms`、`/privacy` | 沿用现有命名 | 继承 `spotlight.css` 全局令牌 | 标准分页与详情参数 | 仅在抽屉「帮助与文档」及页脚露出，不挤占顶栏 |
| **账户与分销** | `/me/*`、`/auth/*`、`/reseller/*` | 沿用现有命名 | 沿用现有页面（`/reseller/*` 独立控制台外壳） | `?redirect=` 保持原样 | 鉴权守卫不变 |

### 2.2 路由切换、滚动与 SEO 规范

1. **组件实例复用（零闪烁）**：`/` 与 `/products/:slug` 在 `spotlight` 模板下解析到同一个 `spotlight/Home.vue` 模块，切换不同商品时 Vue Router 原地更新参数，不触发卸载/重挂载，顶部商品胶囊和目录数据持续常驻内存。
2. **参数清洗规范**：
   - 在 `/` 或 `/products/a` 切换至商品 `b` 时，`buildSpotlightProductRoute('b', route.query)` 仅保留全局会话类参数（`aff`、`template` 等），自动清除商品级残留参数（`product`、`sku`、`panel`），防止将商品 A 的 `sku` 或已打开的 `panel` 带入商品 B。
   - 打开/关闭详情抽屉仅操作 `panel` 参数（使用 `router.replace`），关闭抽屉后 URL 恢复干净的 `/products/:slug`，不污染浏览器返回栈。
3. **滚动行为规则**：
   - `/` ↔ `/products/:slug` ↔ `/products/:other` 切换时：由于商品页已改为单屏无平铺长文，始终返回 `false` 保持视口稳定；进入 `/products`、`/checkout` 等新页面回到 `{ top: 0 }`；前进/后退优先恢复 `savedPosition`。
4. **SEO 与分享卡片**：
   - `/`：`canonical` 指向站点根路径 `/`，`og:type = website`，使用站点全局 SEO 标题与描述。
   - `/products/:slug`：`canonical` 指向 `/products/:slug`，`<title>` 为 `{商品标题} - {站点名}`，`og:type = product`，自动写入标准 Schema.org `Product` JSON-LD（含价格、币种、库存状态、分类与主图）。**即使富文本详情藏在抽屉内，页面 `<head>` 的 SEO 元信息与结构化数据依然完整，不影响搜索引擎收录。**

---

## 3. 导航与菜单引导体系设计（容易引导用户选择）

核心设计原则：**全站导航心智一致、第一眼就知道有什么可买、3 秒内完成从发现到选品的路径、不把冷门入口堆在顶栏。**

### 3.1 桌面端顶栏 3 区固定结构（全站一致，不再跨页变形）

```text
+---------------------------------------------------------------------------------------------------+
| [Logo PAY4GPT]       [ ChatGPT | Codex接码  ┆  全部商品 ▾ ]       [ 中 ] [ ☾ ] [ 我的订单 ] [ ≡ ] |
+---------------------------------------------------------------------------------------------------+
     左侧：品牌锚点                 中央：统一选品引导胶囊（全站一致）            右侧：高频工具与抽屉
```

1. **左侧区（品牌锚点）**：站点 Logo + 名称，点击始终回到 `/`（聚焦展台默认首推商品）。
2. **中央区（全站统一的选品引导胶囊）**：
   - **彻底解决跨页变形问题**：无论用户处于 `/`、`/products/:slug`、`/products`、`/categories/:slug` 还是 `/guest/orders`、`/invoice`，中央胶囊的**骨架保持一致**——左侧始终是「核心商品直达」，右侧是「全部商品 / 探索浮层」，只是高亮项随当前路由自然切换（在 `/products/chatgpt` 高亮 `ChatGPT`，在 `/products` 高亮 `全部商品`）。
   - **按商品规模自适应展示策略**（由共享目录 Store `useSpotlightCatalogStore` 驱动，一次拉取全站复用，不再每切一页重拉）：
     - **精选小店模式（上架商品数 1–4 个，如当前 Pay4GPT 2 个商品）**：
       - 直接列出全部上架商品胶囊（带自适应图标 + 简短标题）+ 柔和分隔线 + `全部商品`（若仅 1–2 个商品且无多分类时，可仅在 `>2` 个商品或存在多分类时露出 `全部商品`，或保留轻量 `全部 ▾` 入口以便搜索与查看全部服务）。
     - **成长/多品类模式（上架商品数 ≥ 5 个）**：
       - 左侧展示前 3–4 个置顶/精选商品（默认取排序靠前的有货商品，支持 `S08` 后台手动指定 `pinned_product_slugs`）。
       - 右侧提供 **`全部商品 ▾` 交互式导购浮层（Popover）**：悬停或点击展开两栏/网格面板——按**有商品的分类**分组（自动过滤 0 商品空分类），每项显示「自适应小图标 + 商品名 + 一句话卖点 + 起步价（如 `¥87 起`）」，底部附带 `查看全部 N 件商品 →` 跳转 `/products`。
   - **高频增值服务入口规则**：若后台开启了「开票服务（`/invoice`）」或「接码专区（`/sms`）」，仅在顶栏不超 5 个胶囊项时露出 1 个紧凑文本胶囊，或者统一归入右侧抽屉「交易与服务」置顶区，确保顶栏永不拥挤换行。
3. **右侧区（精简高频工具）**：
   - **`我的订单` 胶囊按钮**：高频强刚需，常驻醒目位置（未登录进 `/guest/orders`，已登录进 `/me/orders`）。
   - **`购物车` 图标**：**智能显隐**——仅当 `cartCount > 0` 或商店中存在支持加购的非直充商品时展示；纯直充店铺且购物车为空时自动隐藏，减少无用图标。
   - **语言切换**（`中 / 繁 / EN`）+ **主题切换**（`☀ / ☾`）。
   - **侧滑抽屉入口（`≡`）**：已登录态可展示简洁用户头像/首字母标识，强化登录态感知。

### 3.2 侧滑抽屉菜单 4 分区结构（清晰的视觉分组）

抽屉菜单按用户意图划分为 4 个清晰区块，每个区块带极细小标题（11px uppercase/muted），并把 `z-index` 提升至 `z-[10000]` 且底部预留 `pb-20` 安全区，彻底防止第三方悬浮客服气泡（如 Tidio）遮挡底部按钮：

| 分区 | 包含内容 | 展示规则 |
| --- | --- | --- |
| **1. 精选商品（快速选购）** | 前 4–6 个上架商品（图标 + 名称 + 起步价）+ `全部商品` | 让用户在任何次级页面（如订单页、开票页）都能一键选品 |
| **2. 交易与服务** | `我的订单`、`购物车`（有商品或支持加购时）、`开票服务`（启用时）、`接码专区`（启用时） | 高频交易与自助工具集中区 |
| **3. 帮助与动态** | 后台 `nav_config` 启用的内置项（`博客/指南`、`公告`、`关于我们`）与自定义导航链接 | 严格复用 `useNavConfig()`，尊重后台开关与排序 |
| **4. 偏好与账户** | 主题切换、语言切换（移动端）、登录/个人中心与退出登录 | 固定于抽屉底部安全区，不被外部浮窗遮挡 |

### 3.3 移动端引导与首屏体验（`390×844`）

1. **单行紧凑商品胶囊条**：替代现有的 2 列高卡片（当前高度约 72px），改为单行可横向滑动的紧凑胶囊轨（高度 40px，图标与文字同行排列，支持自动滚动将当前选中商品居中）。
2. **紧凑金属银行卡**：移动端展台区适当收敛上下留白（`py-2`），卡宽 `min(336px, 88vw)`，去掉卡下重复的商品标题，把垂直空间让给下方的核心规格选择区。
3. **吸底快捷购买条（按需浮现）**：当移动端主 CTA 按钮（`确认订单 →`）滚出可视区时，底部平滑滑出极简吸底条（左侧显示「当前规格 + 实时价格」，右侧「确认订单 →」），同时底部预留安全边距避免与第三方客服按钮重叠。

---

## 4. 「零累赘」信息展示规范与「按需披露」交互设计

### 4.1 购买卡「零累赘」8 条硬性裁切规则

| 模块 | 当前累赘表现 | 新版极简裁切规则 | 生效条件 |
| --- | --- | --- | --- |
| **1. 顶部标签栏** | 正常有货时仍占一行空间；低库存时与下方规格/数量重复报库存 | 仅展示 **1 个交付方式轻标签**（如 `● 自动直充` / `● 自动发货`）；仅在 `low_stock` 或 `out_of_stock` 时追加 **1 个库存状态胶囊**（全卡唯一库存提示） | 始终生效 |
| **2. 标题与副标题** | 副标题过长或为空时占位；部分商品副标题与说明完全一致 | 标题 1 行；副标题限制最多 1 行精炼卖点（`extractSpotlightSubtitle`，≤ 48 字）；无卖点时不占位 | 始终生效 |
| **3. 单规格商品** | `Codex接码` 显示 1 个无法切换的 `默认规格` 单选卡片 | **`activeSkus.length <= 1` 时完全隐藏规格选择区**；直接用标题、副标题与底部合计价表达完整信息 | 非直充单 SKU 商品 |
| **4. 单地区/单渠道直充** | `ChatGPT` 的 `Plus 1M` 仅 1 个地区 `菲律宾` 时，仍渲染整块 `选择地区` 标题与大卡片 | **`options.length === 1` 时隐藏选择网格**，改为一行紧凑只读元信息条（如 `充值节点：菲律宾`）紧贴规格组下方；仅当 `options.length >= 2` 时才展开 2 列选择卡片（含绿色 `最低` 标） | `isDirect \|\| isHostedRecharge` |
| **5. 固定数量步进器** | `Codex接码` 库存为 1 时，仍渲染灰掉不可点的 `- [1] +` 与 `每单最多 1 件` | 当直充商品 OR `quantityEffectiveLimit !== null && quantityEffectiveLimit <= quantityEffectiveMin` 时，**完全隐藏数量行** | 所有固定 1 件商品 |
| **6. 合计与微文案** | `合计` 下方固定一行废话 `确认后进入结算与支付` | **移除废话微文案**；仅保留 `合计` + 优惠标签（会员价/批发价/活动价）+ 清晰等宽价格；可选在后台配置 1 句真实价值承诺（如 `报价即结算价，无手续费`） | 始终生效 |
| **7. 次级操作行** | 首页底部同时出现 `商品说明` 和 `完整详情 ↗` 两个入口 | **合并为唯一清晰入口**：左侧按需显示 `加入购物车`（仅非直充可加购时），右侧仅保留 1 个 **`商品说明与教程`**（有教程/指南时附极轻量角标如 `含教程`） | 始终生效 |
| **8. 银行卡卡面信息** | `Codex接码` 上下重复两次 `增值服务`；页面四处重复 `ChatGPT`；10 个无区分圆点 | ① `brandName` 与 `sublabel` 同名时去重（隐藏 `sublabel`）；② 去掉卡下方重复的商品主标题，改为紧凑规格切换指示条（如 `‹ Plus 1M · 1 / 4 ›` 或按订阅/点数分组的小圆点）；③ 单规格商品不显示翻页箭头与圆点 | 始终生效 |

### 4.2 商品详细信息「按需渐进披露」抽屉设计（`SpotlightDetailDrawer.vue`）

核心原则：**购买页负责「做决定 + 下单」，详情抽屉负责「答疑 + 看教程 + 读延伸内容」；用户不点不打扰，一点即得全部信息。**

1. **视觉形态**：
   - 桌面端：右侧滑出抽屉（`w-[min(560px,92vw)]`，毛玻璃遮罩 `bg-black/30 backdrop-blur-xs`，`z-[10000]`，顶部吸顶标题栏 + 底部吸顶快捷操作栏）。
   - 移动端：底部滑出半屏/全高抽屉（`max-h-[86vh] rounded-t-[24px]`，顶部轻触指示条，支持点击遮罩或 `×` 关闭）。
2. **动态智能 Tab（仅当有内容且 ≥ 2 个分区时才显示 Tab 栏，避免空 Tab）**：
   - **Tab 1：`商品说明`**
     - 展示经 `DOMPurify` 净化的富文本 `content`；若无 `content` 且 `description` 比购买卡副标题更长（如多行说明），展示完整 `description`。
     - 若两者都没有或与购买卡副标题完全一致，则不展示冗余重复段落（如 `Codex接码` 副标题已是全部说明时，无需为了凑抽屉而重复渲染同一句话；若商品既无额外说明也无教程/文章，直接隐藏「商品说明」触发按钮！）。
   - **Tab 2：`开通教程`（按需出现）**
     - 当该商品或其分类命中后台配置的教程关联（复用 `aurora_config.product_tutorial_links` 或 `spotlight_config.product_tutorial_links`）时自动出现。
     - 展示教程标题、时长徽标、核心步骤摘要，并提供 `打开交互式视频教程 →` 按钮直达 `/tutorials/:slug`。
   - **Tab 3：`相关指南`（按需出现）**
     - 当 `detailProduct.related_posts.length > 0` 时出现。
     - 以紧凑清单卡片展示相关文章标题、摘要与发布日期，点击直达 `/blog/:slug`。
3. **抽屉底部吸顶行动条**：
   - 展示当前已选规格与实时价格 + 一键 `立即下单 →`（直接关闭抽屉并触发 `buyNow()`，缩短阅读说明后的转化路径）。
4. **URL 联动**：
   - 点击「商品说明与教程」时可选将当前 URL 静默 `replace` 为 `?panel=details`（或切到教程 Tab 为 `?panel=tutorial`），方便客服直接发送 `https://pay4gpt.com/products/chatgpt?panel=details` 引导客户先看须知；关闭抽屉自动清理 `panel` 参数。

### 4.3 银行卡彩色图标对比度自动保护机制

针对实测中 `Codex接码`（钴蓝气泡图标叠在钴蓝金属卡片上导致隐身）的问题，在 `adaptiveIcon.ts` 与 `SpotlightStage.vue` 建立通用视觉保护：

1. **扩展 `adaptiveIcon.ts` 输出图标色相特征**：
   - 在现有 32×32 离屏像素采样中（零额外解码成本），对 `transparent-color` 类图标顺便计算**前景平均色相/亮度**（`dominantColor: { r, g, b, hue, saturation, luminance }`）。
2. **卡面图标对比度守护（`SpotlightStage.vue`）**：
   - `mono-dark` / `mono-light` 单色透明图标：继续强制反相为纯白（深色金属卡）或纯黑（浅色铂金卡），清晰锐利。
   - `transparent-color` 彩色透明图标：
     - 检测其前景主色与当前银行卡左上角底色的对比度（WCAG 相对亮度/色相差）；
     - 若色相接近或对比度不足（如蓝标碰蓝卡），自动为左上角 Logo 包裹一层**通透磨砂白玉托盘**（`bg-white/92 dark:bg-white/90 p-2 rounded-[13px] shadow-sm ring-1 ring-black/5`），让彩色图标瞬间清晰凸显，同时右半出血水印自动转为白色半透明浮雕剪影（`brightness(0) invert(1) opacity-[0.12]`），既保留品牌辨识度又彻底杜绝同色隐身！
   - `opaque` 实底图：继续以圆角微边框徽章容器呈现，不强行反相。

---

## 5. 架构边界与现有能力复用映射

### 5.1 仓库硬约束核对

1. **后端分层测试（`internal/architecture/`）**：仅在 `S08` 涉及 Go 代码（`internal/modules/settings/schema/storefront/spotlight.go` 与 `internal/modules/settings/application/site_normalize.go`），不引入跨模块违规依赖，不触碰订单/支付事务路径。
2. **后台 RBAC**：`S08` 复用现有 `/api/v1/admin/settings/site` 接口，无需新增 admin 路由或调整 Casbin 策略。
3. **三语白标约束**：所有新增前台文案同步补齐 `frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`，后台文案补齐 `frontend/admin/src/i18n/index.ts`；通过 `auroraStorefront.test.ts` 全量静态 key 校验与白标正则校验。
4. **包管理器与验证**：统一 `cd frontend/user && pnpm run test && pnpm run build`（Windows 下通过 `corepack pnpm`），完成后清理 `dist/`。

### 5.2 现有模块复用清单

| 现有模块/文件 | 能力 | 在本计划中的复用方式 |
| --- | --- | --- |
| [router/index.ts](../frontend/user/src/router/index.ts) | 模板视图分发、守卫、滚动行为 | `S01` 精调 `/products/:slug` 滚动与参数策略 |
| [useProductDetail.ts](../frontend/user/src/composables/useProductDetail.ts) | 商品详情拉取、SKU/地区/渠道计算、价格/促销/库存/加购/直购 | `S01` 扩展可选 `initialProduct` 或缓存命中能力（完全向后兼容，不改其他模板调用方） |
| [directPurchase.ts](../frontend/user/src/utils/directPurchase.ts) | 直充订阅/点数分离、地区排序与最低价标记 | `S04`、`S05` 直接复用 |
| [HostedRechargeSkuPicker.vue](../frontend/user/src/components/HostedRechargeSkuPicker.vue) | 订阅/点数/地区/渠道选择器 | `S04` 新增可选 prop `compactSingleOption?: boolean`（默认 `false` 不影响其他模板，`spotlight` 传 `true` 启用单选项折叠） |
| [adaptiveIcon.ts](../frontend/user/src/utils/adaptiveIcon.ts) | 离屏像素分类与图标明暗自适应 | `S05` 扩展返回 `dominantColor` / 对比度检测辅助纯函数 |
| [useNavConfig.ts](../frontend/user/src/composables/useNavConfig.ts) | 后台导航开关与自定义链接解析 | `S02` 抽屉「帮助与动态」区直接复用 |
| [site_normalize.go](../internal/modules/settings/application/site_normalize.go) & [aurora.go](../internal/modules/settings/schema/storefront/aurora.go) | `site` JSON 配置归一化与 URL 安全校验 | `S08` 按同一模式新增 `spotlight.go` 归一化 `site.spotlight_config`（零数据库迁移） |

---

## 6. 关键数据结构与状态设计

### 6.1 前台 Spotlight 共享目录与详情缓存（`useSpotlightCatalog.ts`，S01/S02）

为彻底消除「顶栏导航与页面重复拉取目录」「切品白屏闪动」问题，在 `frontend/user/src/templates/spotlight/utils/` 新增轻量内存缓存模块：

```ts
// 逻辑接口示意（存于 frontend/user/src/templates/spotlight/utils/spotlightCatalog.ts）
export interface SpotlightCatalogState {
  loaded: boolean
  loading: boolean
  products: any[]          // productAPI.list({ page: 1, page_size: 48 }) 缓存，含 skus/category/images
  categories: any[]        // categoryAPI.list() 缓存（供导购浮层与 /products 复用）
  detailCache: Map<string, any> // 按 slug 缓存已拉取的完整商品详情（含 content/related_posts/最新库存）
}
```

- **水合零闪烁策略**：
  1. 首次进入 `/` 或 `/products/:slug` 时，若 `products` 尚未就绪，仅展示统一骨架屏（不渲染半成品银卡或错误 CTA）。
  2. 点击顶部商品胶囊切换至 `slug` 时：
     - 若 `detailCache.has(slug)` → **0ms 同步渲染**完整 SKU、价格与金属银行卡，后台静默 `revalidate` 刷新最新库存与价格；
     - 若尚未命中 `detailCache` → 用 `products` 中的该商品摘要（含 `skus` / `fulfillment_type` / `images`）**立即计算首个真实金属卡面与价格**，无空白态、不显示旧商品卡面；
  3. **悬停/空闲预取**：桌面端鼠标 `mouseenter` / `focus` 顶部胶囊按钮时（以及页面首屏加载完成后利用 `requestIdleCallback` 预取前 3 个相邻商品），后台静默预热 `productAPI.detail(slug)` 写入 `detailCache`。

### 6.2 后台可选运营配置（`site.spotlight_config`，S08，零迁移）

存于现有 `settings` 表的 `site` JSON 内，**所有字段均带开箱即用的安全默认值**，站长不配置也能完美运行：

```json
{
  "spotlight_config": {
    "default_product_slug": "",
    "header_max_products": 4,
    "pinned_product_slugs": [],
    "show_all_products_entry": true,
    "hide_empty_categories": true,
    "buy_card_promise": {
      "zh-CN": "报价即结算价，无手续费叠加",
      "zh-TW": "報價即結算價，無手續費疊加",
      "en-US": "Displayed price is final — no extra fees"
    },
    "details_display_mode": "drawer",
    "product_tutorial_links": [
      {
        "category_slug": "chatgpt-go-plus",
        "product_slug": "chatgpt",
        "tutorial_slug": "chatgpt-plus-recharge",
        "title": {
          "zh-CN": "2 分钟原号直充图文视频教程",
          "zh-TW": "2 分鐘原號直充圖文影片教學",
          "en-US": "2-Min Direct Recharge Guide"
        }
      }
    ]
  }
}
```

---

## 7. 分阶段任务卡（S01–S08）

### Phase 1：路由体系、全局导航与引导菜单重构

#### S01：路由体系收敛、状态同步与预加载防闪烁
- **目标**：建立稳定的全站 Spotlight 目录/详情缓存层，打通 `/`、`/products/:slug`、`?sku=`、`?panel=` 的无闪烁切换，消除首屏银卡闪动与切品白屏。
- **依赖**：无。
- **主要修改落点**：
  - 新建 `frontend/user/src/templates/spotlight/utils/spotlightCatalog.ts`：目录/分类/详情内存缓存、按需预取（`prefetchSpotlightProductDetail`）与静默刷新。
  - `frontend/user/src/templates/spotlight/utils/spotlightShowcase.ts`：增强 `buildSpotlightProductRoute`（跨商品切换自动清除 `product` / `sku` / `panel`，保留 `aff` / `template`）；新增 `parseSpotlightPanelParam`。
  - `frontend/user/src/composables/useProductDetail.ts`：新增可选参数 `initialProduct?: MaybeRefOrGetter<any>`（在远端详情返回前可用缓存/列表摘要预填充 SKU 与价格，不破坏任何现有调用方）。
  - `frontend/user/src/router/index.ts`：统一 `scrollBehavior`（单屏展台切品恒定 `return false`，次级页回顶）。
  - `frontend/user/src/templates/spotlight/Home.vue`：接入 `spotlightCatalog`，消除首屏 `登录购买` / 灰银卡闪动与切品过渡空白。
  - `frontend/user/tests/spotlightStorefront.test.ts`：补充参数清理、缓存命中与预取边界单测。
- **验收标准**：
  - 首屏加载不再闪现无 SKU 灰卡或错误的 `登录后购买 →`；
  - 顶部胶囊切换 `ChatGPT` ↔ `Codex接码` 时展台卡片平滑直切无白屏、无旧卡错位；
  - 浏览器前进/后退、直达 `/products/chatgpt?sku=xx`、旧链接 `/?product=chatgpt` 与 `/product/chatgpt` 全部准确落位。

#### S02：全站一致的顶栏引导菜单、多商品导购浮层与分组抽屉
- **目标**：让顶栏菜单在全站保持统一空间心智，既适合 2–4 个精选商品小店，又能优雅扩展到多品类店铺，同时解决抽屉分组与第三方客服挂件遮挡问题。
- **依赖**：S01。
- **主要修改落点**：
  - `frontend/user/src/templates/spotlight/layout/SpotlightLayout.vue`：
    - 直接消费 `spotlightCatalog`，在**所有页面**渲染一致的顶栏中央引导条（精选商品胶囊 + 分隔线 + `全部商品 ▾`；小店直达，多商品触发导购浮层）。
    - 新建 `frontend/user/src/templates/spotlight/components/SpotlightExplorePopover.vue`：按非空分类分组展示商品（自适应图标 + 标题 + 一句话卖点 + 起步价）与直达 `/products` 入口；悬停胶囊项触发 `prefetchSpotlightProductDetail`。
    - 顶栏右侧购物车图标智能显隐（`cartCount > 0 || hasCartableProducts`）；登录态展示轻量账户标识。
    - 重构侧滑抽屉为 4 分区（精选商品 / 交易与服务 / 帮助与动态 / 偏好与账户），抽屉层提升至 `z-[10000]` 并预留底部安全区，避免被第三方客服浮窗（如 Tidio）覆盖。
  - `frontend/user/src/templates/spotlight/Home.vue`：简化对 `headerShowcase` 的耦合（顶栏状态由共享目录 Store 与当前路由自然驱动）；将移动端商品胶囊压缩为单行横向滑动紧凑条（40px 高）。
  - `frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`：补齐导购浮层与抽屉分区三语文案。
- **验收标准**：
  - 从 `/` → `/products/codex-sms` → `/products` → `/guest/orders` → `/invoice`，顶栏结构稳定不变形，随时 1 键直达核心商品；
  - 模拟 2 个商品与 12 个商品（跨 4 分类）两种数据，顶栏均不换行、不拥挤，导购浮层自动隐藏空分类；
  - 抽屉打开时底部「切换主题」与「登录」在叠加第三方右下浮窗下依然可点击无遮挡。

---

### Phase 2：零累赘购买卡、按需详情抽屉与银行卡展台精修

#### S03：商品详情「按需渐进披露」抽屉（`SpotlightDetailDrawer.vue`）
- **目标**：彻底移除商品购买页下方的平铺长文与相关文章，建立清爽单屏购买体验 + 按需唤起的多 Tab 详情抽屉，同时保持 100% SEO 完整度。
- **依赖**：S01。
- **主要修改落点**：
  - 新建 `frontend/user/src/templates/spotlight/components/SpotlightDetailDrawer.vue`：
    - 桌面端右侧滑出 Sheet（`max-w-[560px]`）、移动端底部 Sheet（`max-h-[86vh]`），支持 `ESC` / 点击遮罩关闭、高 `z-index` 与安全边距。
    - 动态 Tab：`商品说明`（仅当存在富文本 `content` 或超出副标题的完整 `description`）、`开通教程`（命中商品/分类教程关联时）、`相关指南`（存在 `related_posts` 时）；仅 1 个有效 Tab 时隐藏 Tab 栏直接呈内容。
    - 抽屉底部吸顶条：显示当前所选规格名 + 价格 + `立即下单 →` 按钮。
  - `frontend/user/src/templates/spotlight/Home.vue`：
    - 移除 `/products/:slug` 下方平铺的 `详细信息` 与 `相关文章` 区块及旧版简易 Modal。
    - 接入 `SpotlightDetailDrawer`，并双向同步 URL `?panel=details|tutorial|guides`（使用 `router.replace`）。
    - 仅当商品确有「可展开的额外内容」（区别于已显示的 1 行副标题，或存在教程/相关指南）时，才在购买卡底部显示唯一触发按钮；彻底移除重复的 `完整详情 ↗` 入口。
    - 保留 `<head>` 的 `usePageSeo` 与 `Product` JSON-LD 输出。
  - `frontend/user/src/templates/spotlight/components/SpotlightBuyCard.vue`：移除多余的 `detailRoute` 双入口逻辑，优化唯一详情入口按钮（支持显示轻徽标如 `含教程`）。
  - `frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`：补齐抽屉 Tab 与按钮三语文案。
- **验收标准**：
  - 访问 `/` 与 `/products/chatgpt`、`/products/codex-sms` 桌面端均呈现纯粹单屏购买页，无页底长文与文章堆砌；
  - 点击 `商品说明与教程` 平滑滑出抽屉，`ChatGPT` 正确展示说明/教程/3 篇指南并可一键跳转或直接下单；`Codex接码` 若说明与副标题完全重复则不弹出废话重复卡片；
  - 直接访问 `/products/chatgpt?panel=details` 自动展开抽屉，关闭后 URL 恢复 `/products/chatgpt`；页面 `<head>` JSON-LD 与 `canonical` 完整无缺。

#### S04：零累赘购买卡与智能折叠规则
- **目标**：严格落实第 4.1 节 8 条裁切规则，让单规格商品与多规格直充商品的购买卡都达到「零多余控件、零重复文案」。
- **依赖**：S03。
- **主要修改落点**：
  - `frontend/user/src/components/HostedRechargeSkuPicker.vue`：新增可选 prop `compactSingleOption?: boolean`（默认 `false`，零影响其他模板）；为 `true` 时，当 `regions.length === 1` 或 `channels.length === 1` 不渲染带标题的大选择框，改渲染一行简洁只读芯片（如 `充值节点：菲律宾`）。
  - `frontend/user/src/templates/spotlight/components/SpotlightBuyCard.vue`：
    - 非直充商品 `activeSkus.length <= 1` 时，完全隐藏规格选择卡片组。
    - 固定数量（`isDirect || isHostedRecharge` 或 `quantityEffectiveLimit !== null && quantityEffectiveLimit <= quantityEffectiveMin`）时，完全隐藏数量步进器与「每单最多 N 件」提示。
    - 库存状态严格收敛到顶部单一位置（仅 `low_stock` / `out_of_stock` 显示；非空多规格列表内仅售罄项置灰标注「无货」，不重复显示 `剩余 N 件`）。
    - 移除合计行下方的 `确认后进入结算与支付` 废话微文案；保留清晰等宽合计价与可选的一句真实价值承诺（如 `无额外手续费`）。
    - 底部为购买卡留出安全留白，避免移动端/桌面端被外部客服浮窗盖住 CTA。
  - `frontend/user/tests/spotlightStorefront.test.ts`：抽取纯决策函数（如 `resolveBuyCardVisibility`）覆盖单 SKU、多 SKU、单地区直充、多地区直充、库存为 1、库存充足等全部组合单测。
- **验收标准**：
  - `Codex接码`（单 SKU、库存 1）：顶部仅 1 处 `自动交付` + `仅剩 1 件`，无 `默认规格` 框、无禁用 `- [1] +`、无重复 `每单最多 1 件`，视觉高度缩减 40%+；
  - `ChatGPT`（单地区 `Plus 1M`）：`选择地区` 折叠为一行 `充值节点：菲律宾`，桌面与移动首屏紧凑清晰；当某规格配置 ≥2 个地区时自动展开 2 列比价选择框（保留绿色 `最低` 标）。

#### S05：银行卡展台精修、图标对比度保护与移动端首屏优化
- **目标**：修复实测中卡面文案重复、彩色图标同色隐身与 10 圆点辨识度低的问题，并优化移动端首屏转化效率。
- **依赖**：S01、S04。
- **主要修改落点**：
  - `frontend/user/src/utils/adaptiveIcon.ts` & `frontend/user/tests/adaptiveIcon.test.ts`：
    - 扩展像素采样结果，对 `transparent-color` 输出前景平均 RGB / 色相与相对亮度，并提供 `needsLightBackdropOnCard(iconColor, cardHex)` 纯函数。
  - `frontend/user/src/templates/spotlight/components/SpotlightStage.vue` & `spotlight.css`：
    - 卡面字段自动去重：当 `sublabel` 与 `brandName` 相同（忽略大小写与空白，如 `增值服务`）时自动隐藏 `sublabel`。
    - 彩色透明图标在同色系/低对比度卡片上自动启用磨砂白底托盘（`bg-white/92 p-2 rounded-[13px]`），右半出血水印改用高辨识度单色浅浮雕，彻底解决蓝底蓝图标隐身。
    - 移除卡下方重复的商品名称标题（避免同屏出现 4 次 `ChatGPT`），替换为紧凑规格分页控制：
      - `slides.length === 1`：不渲染分页条与左右箭头；
      - `2 <= slides.length <= 5`：精致横向胶囊圆点 + 当前规格名轻标签；
      - `slides.length > 5`（如 `ChatGPT` 订阅 4 + 点数 6）：按分组展示紧凑指示条（`‹ ChatGPT 订阅 · 2 / 4 ›` 或 `‹ Codex 点数 · 1 / 6 ›` + 当前组内圆点），一眼看清所在层级。
    - 移动端（`< lg`）：缩小卡面上下留白，并在主 CTA 滚出视口时提供吸底快捷购买条（`SpotlightMobileBuyBar.vue`）。
  - `frontend/user/src/templates/spotlight/utils/spotlightShowcase.ts`：补充卡片分组分页与文案去重纯函数并加单测。
- **验收标准**：
  - `Codex接码` 蓝卡左上角气泡图标与右侧浮雕水印清晰醒目，卡面只显示 1 次 `增值服务`；
  - `ChatGPT` 左卡下方不再出现 10 个难区分圆点与重复 `ChatGPT` 文字，左右箭头/滑动/键盘方向键与右侧规格按钮保持双向同步；
  - `390×844` 移动端首屏即可看到顶部单行切换条、金属银行卡与规格选择区，滚动时吸底 CTA 顺手且不与底部安全区冲突。

---

### Phase 3：全站目录页与交易闭环风格统一

#### S06：全部商品页与分类页精修（`/products`、`/categories/:slug`）
- **目标**：让目录页成为清晰高效的「全局选品广场」，视觉与首页金属银行卡语言一脉相承，消除空分类与巨型图标割裂感。
- **依赖**：S02、S05。
- **主要修改落点**：
  - `frontend/user/src/templates/spotlight/Products.vue`：
    - 分类胶囊栏**默认隐藏 0 商品空分类**（直接访问某空分类 `/categories/:slug` 时保留其当前选中项并展示明确空态与「查看全部商品」按钮）。
    - 在 `/categories/:slug` 下展示极简面包屑 `全部商品 / {分类名}`。
    - 商品卡片视觉预览区改用**缩略金属银行卡样式**（或带受控尺寸 `56×56` 自适应图标 + 轻光晕的画廊卡片，告别撑满整框的巨型卡通图标），展示商品起步价、规格数标签（如 `10 个方案`）与一句精炼卖点。
    - 点击商品卡片直接进入 `/products/:slug` 聚焦展台（对多规格/直充商品提供最佳选品体验），不再强弹不搭调的旧式弹窗。
- **验收标准**：
  - `pay4gpt.com/products` 分类栏仅显示 `全部 2`、`ChatGPT Go/Plus 直充 1`、`增值服务 1`（自动隐藏其余 6 个空分类）；
  - 卡片缩略图比例精致，与首页金属卡面视觉统一，浅/深色下图标对比度均正常。

#### S07：交易闭环与自助页视觉统一
- **目标**：补齐当前仍回退 `classic` 样式的高频交易与自助页面，使 `spotlight` 用户从选品、结算、支付、查单到交付、开票与看教程拥有一致的极简视觉体验。
- **依赖**：S02。
- **主要修改落点**（按高频优先级覆写，全部复用既有 composable 与核心业务组件，不复制业务逻辑）：
  - `frontend/user/src/templates/spotlight/Cart.vue`（复用 `useCart`，极简列表 + 右侧汇总卡）
  - `frontend/user/src/templates/spotlight/Payment.vue`（复用 `usePayment`，聚焦二维码/通道卡片与清晰倒计时）
  - `frontend/user/src/templates/spotlight/OrderDetail.vue` 与 `GuestOrderDetail.vue`（挂载现有白标 `DirectOrderAuthorization.vue` / `HostedRechargePanel.vue`，完整保留管理员交付页直达协助与 404 回退逻辑）
  - `frontend/user/src/templates/spotlight/Invoice.vue` 与 `TutorialDetail.vue`（统一 `sp-card`、`sp-pill-rail` 与留白排版）
  - `frontend/user/src/templates/spotlight/NotFound.vue`（极简 404 卡片 + 快捷返回首页与全部商品）
- **验收标准**：
  - 普通卡密、人工交付、自动直充、托管直充、游客查单、余额/在线支付、开票计算器、互动视频教程、管理员代操作全链路在 `spotlight` 下样式统一且无任何功能回归。

---

### Phase 4：后台轻量化模板配置与全矩阵验收

#### S08：后台可选运营配置（`site.spotlight_config`）与全站回归验收
- **目标**：让站长可在后台微调 Spotlight 首推商品、顶栏精选顺序、承诺条文案与教程关联，保持零配置开箱即用；并完成全矩阵验收。
- **依赖**：S02–S07。
- **主要修改落点**：
  - 新建 `internal/modules/settings/schema/storefront/spotlight.go` 及 `spotlight_test.go`：归一化与校验 `spotlight_config`（限制数组长度、`details_display_mode` 枚举校验、三语文案长度限制、slug 安全校验）。
  - `internal/modules/settings/application/site_normalize.go` & `site_normalize_test.go`：挂载 `NormalizeSpotlightConfig`。
  - 新建 `frontend/admin/src/views/admin/components/SpotlightSettingsPanel.vue` 并在 `Settings.vue` 中仅当选中 `spotlight` 模板时展开显示（复用三语输入组件，补齐 `frontend/admin/src/i18n/index.ts` 三语文案）。
  - `frontend/user/src/templates/spotlight/` 各组件优先读取 `appStore.config?.spotlight_config`，缺省回退默认智能策略。
- **验收标准**：
  - 后台保存 `spotlight_config` 后前台即时生效；未配置或清空字段时前台保持零报错、优雅默认呈现；
  - `classic` / `vault` / `atelier` / `aurora` / `spotlight` 五套模板回归无异常，Go 架构测试、前后台单测与构建全部通过。

---

## 8. 待确认决策项

以下决策在对应阶段开工前可快速确认（若不单独指定，将直接按「默认推荐方案」执行）：

| 序号 | 所属任务 | 待确认点 | 默认推荐方案 |
| --- | --- | --- | --- |
| 1 | S02 | 商店仅 2–3 个商品时，顶栏中央是否保留 `全部商品` 胶囊，还是仅在商品数 `≥ 4` 时露出？ | 始终在右侧保留轻量的 `全部商品 ▾`（既支持搜索与分类浏览，也让扩展到更多商品时导航零跳变） |
| 2 | S02 | 第三方悬浮客服（如站长在「自定义脚本」接入的 Tidio）后续是否保留，还是希望在抽屉/页脚提供站内联系入口？ | 前端做好 `z-index` 与安全区避让（彻底解决遮挡），是否保留 Tidio 或更换语言为简体中文由站长在 Tidio 后台自行决定 |
| 3 | S03 | 详情抽屉打开时，是否需要将 URL 更新为 `?panel=details` 以便运营发直达说明链接？ | **推荐开启**（`router.replace`，不污染返回栈，关闭抽屉立即移除参数） |
| 4 | S03 | 当某个极简商品（如 `Codex接码`）的富文本详情与副标题完全重复且无关联教程/文章时，是否直接隐藏购买卡底部的 `商品说明` 按钮？ | **推荐隐藏**（真正做到零无效点击、零重复废话） |
| 5 | S04 | `ChatGPT` 只有 1 个可用地区（如 `菲律宾`）时，折叠为行内标签 `充值节点：菲律宾` 是否需要同时显示单价？ | 仅显示 `充值节点：菲律宾`（右侧下方合计与左卡均已展示实时价格，避免价格重复 3 遍） |
| 6 | S08 | `spotlight_config` 是否需要提供「允许站长切回详情内联平铺」的兼容开关？ | 可保留 `details_display_mode: 'drawer' \| 'inline'`，默认 `'drawer'` |

---

## 9. 验收矩阵与交付前必跑验证命令

### 9.1 全场景验收矩阵

| 验收维度 | 覆盖任务 | 核心检查项 |
| --- | --- | --- |
| **路由成体系** | S01、S03 | `/` 与 `/products/:slug` 同实例零闪烁切换；`/product/:slug` 与 `/?product=:slug` 自动规范化；`?sku=`、`?panel=` 精准生效且切品自动清理；`<head>` SEO 与 `Product` JSON-LD 完整 |
| **菜单引导力** | S02、S06 | 2 商品小店与 10+ 商品多分类店铺下顶栏结构稳定不换行；`全部商品 ▾` 导购浮层自动隐藏空分类；抽屉 4 分区清晰且不被第三方客服浮窗遮挡 |
| **零累赘展示** | S04、S05 | 单 SKU 隐藏默认规格框；固定数量隐藏步进器；单地区折叠行内芯片；库存最多报 1 处；卡面文案去重；蓝底蓝标对比度清晰；10 规格分组分页一目了然 |
| **按需详情披露** | S03 | 购买页始终保持单屏清爽；详情抽屉按数据动态显示 `商品说明 / 开通教程 / 相关指南` Tab；抽屉底部一键 `立即下单 →` 直通结算 |
| **跨端与双主题** | S01–S07 | `1440×900` 与 `390×844` 无横向滚动；浅/深色切换文字、图标、卡片与水印对比度均清晰；无障碍键盘操作（方向键切规格、`ESC` 关抽屉）正常 |
| **业务与模板隔离** | S01–S08 | `classic` / `vault` / `atelier` / `aurora` 零回归；卡密、人工、直充、托管直充、游客查单、开票、管理员协助全通；三语文案完备且严格白标 |

### 9.2 交付前必跑验证命令

按 [AGENTS.md](../AGENTS.md) 要求，每完成一个任务按改动范围执行以下全部对应命令，通过后删除构建产物（`frontend/*/dist/`、`internal/web/dist/`）：

```bash
# 1. 前台用户端（S01–S08 必跑）
cd frontend/user && pnpm run test && pnpm run build

# 2. 管理后台（S08 必跑）
cd frontend/admin && pnpm run test && pnpm run build

# 3. Go 后端（S08 涉及 .go 改动必跑）
gofmt -l $(git ls-files '*.go')
go vet ./...
go test ./...
```
