# Avanfinity 直充商品开发计划

- **基线**　2026-12-15 · `kafuda` 分支 `be5eb0b9` · 方案待实施
- **接口依据**　[Avanfinity Developer API](./avanfinity-openapi.json) · OpenAPI 3.1.0 · `info.version = 2026-11-01`
- **本轮复核**　2026-12-15 对照 [开发者接入指南](https://www.avanfinity.com/developer#developer-guide)、[在线接口目录](https://www.avanfinity.com/developer#api-reference)、[公开规范](https://www.avanfinity.com/api/v1/openapi.json) 和 [统一对接手册](https://www.avanfinity.com/docs/avanfinity-downstream-api.md)。只读取文档，未调用商户业务接口。
- **历史观察**　另参考 Paycard 项目 `docs/research/avanfinity/` 下的 `README.md`、`01-avanfinity-features.md`、`02-rule-snapshot.md` 和 `06-api-reference.md`。该组资料记录 2026-12-13 普通会员界面，作为模拟数据和测试依据。页面所见不证明本商城拥有相同权限或成交费率。
- **范围**　在商品编辑中新增独立交付类型 `avanfinity`，沿用 [Kafuda 直充](../frontend/admin/src/views/admin/KafudaDirect.vue) 的选品、自动定价、购买与售后体验。已有商品、已付款订单和上游配置保持原样。

> **建议先交付可独立验收的模拟版本。** 先用本地样例跑通目录、定价、结算、交付、对账和退款保护，再开放只读联调。授权方式、地区定价依据、失联订单找回与费用边界核实前，关闭真实资金写入和对外销售。本文不修改线上配置。

## 1. 交付目标与决策

| 场景 | 首期结果 |
| --- | --- |
| 运营建品 | 选择「Avanfinity 直充」，从有效目录挑选套餐及适用地区，设置商品默认溢价、单 SKU 覆盖值和启停。新 SKU 默认关闭 |
| 目录刷新 | 后台手动同步与定时任务走同一逻辑，更新成本及售价。已有溢价、展示名、排序、人工停用状态不被覆盖 |
| 顾客购买 | 主站会员和允许游客购买的商品均支持。单个 SKU、数量 1、立即购买。前台以套餐为主，弱化地区，无卡密库存 |
| 支付与交付 | 站内支付成功后，在父订单页展示一次直充进度。买家确认目标账号后才允许履约，实际交付记录归属唯一子订单 |
| 异常与售后 | 已受理、支付未知、需要验证、确认到账、可人工处理分别建模。客服可查原单、核对证据，退款沿用现有权限并增加渠道校验 |
| 上线隔离 | 新插件独立配置、表、密钥、队列和开关。关闭或故障只影响新渠道。切换开关不把在途订单转交其他供应商 |

### 1.1 标识与边界

- 后台商品、订单行和内部路由使用精确值 `fulfillment_type = "avanfinity"`，拟新增 `FulfillmentTypeAvanfinity`。插件名、后台页面路由段统一为 `avanfinity`。保留 Kafuda 的 `kafuda_gpt_direct` 和 Quefa 的 `quefa_hosted`。
- 商品、购物车草稿、买家订单使用既有公开值 `gpt_direct`。前端只按公开能力渲染，后端从数据库商品或已售订单快照决定处理器。禁止接受买家传入的供应商、商户配置、价格或上游订单号作为路由依据。
- 首期只接 OpenAI 订阅和目录明确支持的额度套餐。排除 CDK、TG、Muse、短信、钱包入金、用户虚拟卡管理、外部支付卡、自定义代理和自动跨渠道补单。上游商户资金与站内用户钱包、现有虚拟卡模拟模块完全分离。
- 本文所有新增路径、表名、开关、时间间隔及测试目标均为工程提案。第 2 节的上游接口和下表中的现有入口来自本地规范与代码。后续换版先对比实际 `paths` 和 `components.schemas`，不要根据摘要里列出的接口总数推断能力。

### 1.2 选用哪条直充链路

| 对比 | 普通直充订单 + `autoCard`（首选） | 自动任务 `auto-orders`（后续可选） |
| --- | --- | --- |
| 创建和查询 | `POST /gpt-direct/orders`，按订单 UUID 查详情 | `POST /gpt-direct/auto-orders`，按任务 UUID 查询 |
| 套餐 | 请求模型支持五个订阅档位及符合格式的 `credits_N`，仍须与实际可售目录和预检取交集 | `GptAutoInput.plan` 仅有 `go`、`plus`、`pro_5x`、`pro_20x` |
| 关联与恢复 | 有 `clientRequestId`、单次预检令牌、订单版本、支付证据和费用明细 | 入参没有 `clientRequestId` 和 `preflightToken`。任务及其尝试中的订单 ID 是不同标识，只有创建密钥能查任务 |
| 预算 | 预先核定开卡、初充、费用及本地支出上限。普通订单不接受 `maxTotalDebitUsd`，首期关闭追加尝试 | 有 `maxTotalDebitUsd`，需额外 `cards:open`、`cards:recharge`。依据 `forceNewCard` 存在最多两次尝试的情况 |
| 选择理由 | 与现有按子订单追踪、套餐覆盖和人工核对更吻合 | 若业务必须由上游硬性限制总支出，可单独评估此模式及四档限制 |

同一履约意图只用一种协议。首期不实现两个创建入口之间的自动切换。普通订单超时后调用自动任务会产生第二个付款意图。未来扩展时需固化 `mode`，分别存储任务 UUID、尝试订单 UUID 和各自状态，不能让某一尝试的回调直接完成整笔任务。

### 1.3 仓库接入点

| 已有位置 | 现状和计划改动 |
| --- | --- |
| [插件注册表](../internal/plugin/directfulfillment/registry.go) · [Kafuda 适配器](../internal/plugins/kafudagpt/plugin.go) | 插件接口已支持初始化、后台路由、角色规则、模型迁移。新增 `internal/plugins/avanfinity` 并独立注册，使用模块与工作流实现业务 |
| [容器启动](../internal/app/container/bootstrap.go) · [迁移注册](../internal/bootstrap/database/migrations/registry.go) · [内置角色](../internal/authz/bootstrap.go) | 三处检查插件导入。现有容器除 `DirectPlugins` 外还有具体模块断言。增加新模块装配及空依赖处理，验证独立启动迁移和 RBAC 初始化 |
| [商品写入依赖](../internal/app/container/services_foundation.go) · [订单依赖](../internal/app/container/services_application.go) · [前台路由装配](../internal/app/httpserver/router.go) | 现有直充目录、交易条款和前台可售性依赖直接绑定 Kafuda。新增独立依赖，按内部类型分派。不能用后注册的实例覆盖原实例 |
| [交付常量](../internal/constants/constants.go) · [类型规范化](../internal/modules/catalog/product/domain/purchase_policy.go) · [订单判定](../internal/modules/order/domain/order.go) | 补公开映射、零库存判定及类型白名单。梳理 `HasDirectRecharge()` 调用方，先区分供应商再进入原来的专属分支，防止误读 Kafuda 表或降级为普通人工发货 |
| [商品展示](../internal/modules/catalog/product/transport/http/public_view.go) · [商品查询](../internal/modules/catalog/product/application/query.go) | 扩展可售版本、最低可售价格及缺货判断。同步核查分类统计、商品列表、购物车、卡密导入、映射、渠道 API、分站和上游导出中的排除清单 |
| [订单装配](../internal/bootstrap/order/wiring.go) · [状态读取](../internal/bootstrap/order/adapters.go) | 当前会员、游客、管理员协助及人工操作均有 Kafuda 专属绑定。保留原实现，按唯一履约子单分派，Avanfinity 不能依赖 Kafuda 启用 |
| [后台订单查询](../internal/modules/order/infrastructure/gormstore/order_store.go) · [退款校验](../internal/modules/order/application/refund/direct.go) | `direct_review` 目前关联 Kafuda 表并限定 `orders.user_id > 0`。增加 Avanfinity 独立条件，覆盖合法游客订单，保留原渠道筛选行为。所有退款及状态修改入口补并发保护 |

## 2. 上游协议基线

[开发者指南](https://www.avanfinity.com/developer#developer-guide) 给出的本站 API 基址为 `https://www.avanfinity.com/api/v1`。建议配置只保存站点源 `https://www.avanfinity.com`，客户端为下表各请求拼接一次 `/api/v1`。后端限定目的域名、禁用重定向、拒绝内网及异常地址，连接和读取均需超时、响应体限长。范围外的公开兑换接口有独立的操作级基址，不套用这里的拼接规则。

### 2.1 哪些信息可以直接采用

| 核对项 | 结论 | 实施要求 |
| --- | --- | --- |
| 接口数量 | 以 HTTP 方法和路径计，开发者页面与本地快照均有 82 项，公开 JSON 有 96 项。对比时忽略对象键顺序，所有共有路径的字段及组件模型一致。14 项差额来自 X Direct 6 项和 X CDK 8 项 | 保留当前仓库快照。两份规范均列有 16 项 OpenAI Direct 操作、23 类 Webhook。每次升级重新比较接口和枚举，不能只看版本号 |
| 套餐范围 | 手册的普通下单旧示例只写四档，更新说明和 `GptCreateOrderInput` 覆盖五档订阅及点数，`GptAutoInput` 仍只有四档 | 以具体请求模型确定支持上限，按实际账户目录、适用地区及本次预检逐层收窄。套餐不因网页出现就自动上架 |
| 交付判定 | 手册第 8 节沿用较早的状态组合，当前 `GptOrder` 还提供支付和到账证据 | 资金结清与权益到账分开验证。按第 5.3 节保守处理冲突，尤其不能把平台侧已补偿解释成买家已经收到退款 |
| 证据记录 | 规范声明、页面可见、当前商户获权、受控联调验证相互独立 | 后台按能力展示这四项证据及最近核验时间。未知标为未验证，只读测试不得点亮实付能力 |

### 2.2 本期接口清单

| 接口 | 权限与响应 | 用途与限制 |
| --- | --- | --- |
| `GET /gpt-direct/plans` | `gpt:read`，200 | 读取 `data.version`、`plans`、`checkoutCountries`、服务费与金额边界。批量并发数只是容量快照 |
| `GET /products` | `products:read`，200 | 读取商户可用的卡产品、费用、限额及开卡报价版本。这里的 `productCode` 不等于商城商品 ID 或套餐键 |
| `GET /gpt-direct/observed-quotes` | `gpt:read`，200 | 按套餐、国家、币种提供历史成功参考。规范禁止缓存，且旧报价仍可能返回。只用于即时参考，不能直接作为本次付款依据 |
| `GET /balance` | `account:read`，200 | 读取可用额 `balance`。风险锁定已包含重试预留，不能再次扣除。余额读取不提供并发预占保证 |
| `POST /gpt-direct/preflight` | `gpt:write`，要求来源 IP 白名单，200 | 返回 `GptPreflightResult` 或 `GptLoginChallenge`。只有完成预检且目标报价有效才能继续 |
| `POST /gpt-direct/orders` | `gpt:write`，来源 IP 白名单及 `Idempotency-Key` 必需，202 | `data` 为 `GptOrder`。受理或幂等重放均可能返回 202，随后查详情。普通订单自动开卡所需的附加权限需单独核实 |
| `GET /gpt-direct/orders/{id}` | `gpt:read`，200 | 读取 `data.order` 和 `data.events`，用原单快照核实付款、到账与费用。404 不证明从未创建 |
| `GET /gpt-direct/orders` | `gpt:read`，200 | `data.list`、`data.total`。仅声明 `page`、`page_size`、`q`，其中 `q` 为邮箱子串查询。没有按外部流水号精确查询的接口 |
| `POST /gpt-direct/orders/{id}/cancel` | `gpt:write`，来源 IP 白名单，200 或 202 | 仅限尚未进入支付且允许取消的原单。202 表示受理，按原单幂等。重试链已不可取消时可能返回 200 和 `canCancel=false`，此时未发起取消。两种响应都要查原单。首期不向买家开放此写操作 |

### 2.3 请求和权限

1. 商户请求携带 `X-App-Id`、`X-App-Secret`，只在服务端读取。写操作从已登记的固定出口发出。测试连接只读，不能通过创建订单测试权限。Webhook 使用独立密钥。
2. 成功需联合检查 HTTP 状态、`code == 0` 和必需字段。错误按 HTTP 状态与可选 `errorCode` 分类，保留脱敏的 `requestId` 或 `X-Request-Id`。不匹配人类可读错误文本，不假设网关错误都有 JSON。
3. 请求体采用 `application/json`。金额使用十进制字符串和整数最小货币单位，禁用浮点和科学计数法。普通 `Decimal` 最多六位小数，`InputAmount` 最多四位。美元计算和原始对账值使用 decimal，保留字段要求的精度。仅在转为商城结算金额时使用两位精度的 money 类型。
4. 同一业务请求的幂等键长度 8–128，按规范字符集生成。建议服务器生成随机 UUID，与 `clientRequestId` 分字段持久化。后者最长 80，限字母、数字及 `_.:-`，禁止包含邮箱、账号或密钥。
5. [手册第 2–3 节](https://www.avanfinity.com/docs/avanfinity-downstream-api.md) 提示新应用默认只有 `products:read`。只读目录还要 `gpt:read`，读取余额要 `account:read`。写入单独核实 `gpt:write` 及相应卡产品能力。普通直充只查订单详情，无需为此额外申请通用资金查询、卡片敏感信息或 CDK 权限。
6. 记录实际服务端出口，仅放行必要地址。手册列出 IPv4 前缀范围 `/24`–`/32`、IPv6 `/64`–`/128`，单个固定地址优先。控制台管理密钥、权限或回调配置要求近期登录，商城不代管控制台登录。应用密钥和回调密钥分别保管，分别轮换。

### 2.4 收到 202 后查哪个对象

| 创建响应 | 需保存的标识 | 后续读取与终态 |
| --- | --- | --- |
| 普通 GPT 直充 `GptOrderResponse` | `data.id` 是订单 UUID，另核对 `data.clientRequestId` | 查 `GET /gpt-direct/orders/{id}` 的 `data.order`。本期唯一的直充下单流程 |
| 自动任务 `GptAutoResponse` | `data.id` 是任务 UUID，尝试中的 `orderId` 可能为空 | 查 `GET /gpt-direct/auto-orders/{id}`，任务仍在等待或需要操作时不能重复建单。仅供后续评估 |
| 独立卡资金操作 `PendingOperationResponse` | 顶层 `operationId` | 查 `GET /operations/{id}`，终止轮询看 `terminal`，结果看状态。本期不单独调用开卡或充值写接口 |

先按调用接口选择响应模型。普通订单即使使用了 `autoCard`，也不能把订单 UUID 传入资金操作查询。标识缺失按第 6.2 节处理。

## 3. 目录、SKU 与自动定价

### 3.1 可售组合怎么确定

1. 先读取套餐及商户卡产品。订阅按 `go`、`plus`、`pro_5x`、`pro_20x`、`pro_25x` 识别，额度目录列出 `credits_250`、`credits_1000`、`credits_2500`、`credits_5000`。不凭创建接口允许的格式自行生成任意额度，不把 `pro_25x` 套用旧渠道的其他档位文案。
2. 只接受已启用套餐、`checkoutCountries` 明确的国家和币种、运营批准的卡产品。核实 `googleChatgptBlocked`、`restrictedMerchants`、开卡限额及报价版本。拒绝受限、缺字段、冲突或不明组合。展示用 BIN、成功率、CDK 地区开关均不参与可售判断。
3. 目录的套餐列表与地区列表相互独立。**不得做笛卡尔积自动上架。** 后台分为候选、已核价、可售、需复核、已停售。候选必须获得可用于定价的套餐和地区匹配证据。真实订单仍以目标账号预检为准。
4. 首期单商户配置。业务键采用 `profile + plan + country + currency`，在商品内唯一。建议生成稳定的 `AV-{PLAN}-{COUNTRY}-{CURRENCY}` 编码，超长或冲突使用稳定摘要。显示名和排序独立，禁止依靠翻译文本判断套餐。旧 SKU 不原地改绑到不同组合。
5. 复用 [SKU 字段](../internal/modules/catalog/product/domain/sku.go) 的 `direct_catalog_revision`、`direct_cost_configured`、`direct_markup_percent`、`spec_values` 和三语名称。币种、配置版本等私有维度在服务端绑定中存储。若同一国家有多币种，首期只允许同一商品下的同套餐同国家启用一个币种，防止前台按地区分组误选。
6. 组合消失、重新上架、币种变更、商户或卡产品切换时提升可售修订号并要求重新确认。纯价格变化进入价格更新流程，不清空 SKU 主键、管理启停或优惠券绑定。旧编辑页不得以过期版本重新启用失效组合。

**用 Paycard 的 F17、F18 记录验证映射**

| 2026-12-13 的页面观察 | 落地规则 |
| --- | --- |
| ChatGPT 页历史采价包含 208 个地区，当时可选地区只有 PH、US、JP、IN、KR、EG、CL | 将 208 与 7 的差异做成模拟用例。地区候选只取当次 `checkoutCountries`，再核验具体套餐。历史列表不能扩充销售范围，七个样本也不能写死 |
| 页面显示 Pro 5x、10x、25x，接口键含 `pro_20x`。手册的升级报价示例也存在展示倍率和键名不同的情况 | 以 `GptPlan.key` 绑定，用实时 `label` 和运营核准的三语名称展示。后台并列显示键与名称，核实实际权益前禁止猜测 10x 与 20x 的对应关系或套用其他渠道的 Pro 名称 |
| 页面支持自定义点数，普通订单模型允许 `credits_N`，N 为 250–9,999,999 的整数 | 首期只开放目录明确列出的点数档位。自定义点数留作扩展，必须取得该精确点数的独立报价，不按固定档位做比例插值 |
| 16 个卡产品对应 15 个不同 BIN，`XL446619` 和 `P4466BD` 有相同前缀，起充额和收费条件不同。部分产品同时有 AI 用途标签和商户限制 | 用商户、`productCode` 和报价版本关联规则。结构化限制优先于营销标签，信息矛盾时停用并核对。不得按 BIN 合并费率或认定可用 |

### 3.2 哪些价格能用

| 来源 | 可做什么 | 不能做什么 |
| --- | --- | --- |
| `GptPlan.expectedAmountMinor` 与 `currency` | 非空、正值、币种及小数位可确认、且供应商确认适用于目标地区时，作为目录估算基数 | `minAmountMinor`、`maxAmountMinor` 可为空，只做同币种边界校验，不当作报价。不能默认每种币都是两位 |
| `observed-quotes` 的 `amountUsd`、`observedAt`、`fxDate` | 运营按需即时参考，标明时间及历史性质，响应设 `no-store` | 不落库、不入 Redis、不保存响应或用作持久定价表。不可用 `/openai-prices`、CDK 价或全站统计回填 |
| 经确认可持久化的地区价格源 | 用于缺少可信目录基数的组合，记录来源、币种、有效期及版本 | 当前规范未提供覆盖所有组合的可持久化价目表。缺依据时保持候选或停售，不能让运营手填零成本绕过 |
| 本次预检的 `quotes[plan]`、`quoteEstimatesUsd[plan]` | 仅校验当前订单、地区、币种、时间、费用和预算，按规范处理授权 | 不使用 `displayQuoteEstimatesUsd` 执行付款。不把一次个人预检结果推广到所有顾客 |
| 原单 `financials` | 复核实际成本及利润，区分扣款、冻结、释放和未决 | 不覆盖历史订单成交价或把暂时缺失的金额写成零 |

**定价原则**　首期按 CNY 销售。沿用平台汇率服务，验证汇率新鲜度与方向。缺价、汇率过期或费用口径不明时不生成新售价。已有价格保留供排查，对应 SKU 停售。其他币种站点在完成币种适配前禁止发布该类型。手册中 24 小时样本和 6 小时汇率窗口属于 CDK 动态报价，不能用来决定普通直充的缓存期限。

### 3.3 分开计算预计成本、支出预算和前台售价

- 工程假设为首期使用独立开卡，不复用现有卡，不追加第二次尝试。预估成本包括订阅或额度净价、服务费、开卡费、初充手续费和已明确适用的其他不可回收费用。初充本金和支付金额存在重叠，不能把二者相加作为成本。剩余资金是否可回收需独立对账，未确认部分列为资金风险。
- 把 `data.version` 映射为 `pricingVersion`，将所选套餐的 `customerServiceFee` 原样映射为 `expectedCustomerServiceFee`。超过写接口允许精度时停止提交，不能自行截断。`serviceFeeUsdMinor` 另用于核对单位和关系，禁止把两个字段相加。Paycard 记录的普通会员服务费 0.20 美元只是历史样本。
- 普通订单 `autoCard` 的 `initAmount` 至少为 `ceil2(quotedAmountUsd + 3)`，同时满足产品上下限和已确认的额外缓冲要求。与 `fundingBufferUsd` 的关系须确认，不能叠加两次。初充手续费按 `ceil4(initAmount × rechargeRate)` 核算。开卡费、初充手续费、报价版本与 `/products` 校验一致。
- 支出预算按初充本金、开卡费、初充手续费、服务费及已确认的额外支出计算。分别设置单笔、累计未决和日支出上限。按商户配置原子预占，监控可用余额，支付未知时保留占用。本地上限不能替代上游硬限额，无法证明最大敞口时禁用实付。
- 为商品新增独立的 `avanfinity_pricing`，复用 [DirectPricing.Price](../internal/modules/catalog/product/domain/pricing.go) 和 `ValidDirectMarkup`。禁止写入 `kafuda_pricing`。成本与售价只读，生成、编辑、同步、预览共用后端算法，前端预览不得作为写入依据。

```text
C = round2(按各币种分别折算后相加的预计成本 CNY)
若 SKU 覆盖值非空，M = C × SKU 溢价百分比 ÷ 100
否则，M = min(C × 商品默认百分比 ÷ 100, 商品默认加价上限)
P = ceil(max(C + M, 0))
```

`null` 表示继承，显式 `0` 表示零溢价。商品默认加价上限为零时默认加价也是零，SKU 覆盖值按现有实现不套商品上限。拒绝负值、非法精度和不完整的默认规则。售价取整后再进入平台既有会员、促销、优惠券及开票流程。创建订单时再校验优惠后商品净额和允许的成本风险，不能把开票费或支付手续费当成商品收入。

| 模拟成本 CNY | 规则 | 应有售价 CNY |
| ---: | --- | ---: |
| 101.20 | 默认 10%，加价最多 15 | 112 |
| 101.20 | 单 SKU 覆盖 0% | 102 |
| 101.20 | 单 SKU 覆盖 20% | 122 |
| 200.00 | 默认 10%，加价最多 15 | 215 |
| 101.21 | 从 101.20 涨价，默认 10%，上限 15 | 112，仍须更新成本及计算版本 |

**精度回归样例**　Paycard 的 `02-rule-snapshot.md` 记录了一笔未提交的开卡试算。以初充 21.00 USD、开卡费 0.90 USD、费率字符串 `0.009` 模拟，初充手续费为 0.1890 USD，钱包开卡支出为 **22.0890 USD**。这是开卡部分，未含直充服务费，不能据此填写整笔 SKU 成本。将初充改为 21.01 USD 时，手续费按 0.18909 向上取为 0.1891，支出变为 22.0991 USD。

[商城 money.Amount](../internal/shared/money/amount.go) 在转换及入库时会舍入到两位。对上游报价、预占、实际流水使用可无损往返的十进制文本或固定精度整数，禁止经过该类型后再对账。按 22.0890 汇总 1,000 笔应为 22,089.0000 USD，若逐笔先舍入到两位会多出 1 USD。比例、百分数和基点应有不同的字段类型。商户等级、产品费率或报价版本变化时重新计算，不能把会员页最低价作为全局费率。

### 3.4 同步事务与并发

1. 手动和定时同步共用服务，按配置加短租约。事务外拉取目录、卡产品、允许持久化的价格与汇率，完成格式和完整性校验。异常空响应或缺页不能覆盖全量目录，保留上一版直至有效期到期，明确撤销的组合立即禁售。
2. 参考 [Kafuda 同步事务](../internal/bootstrap/kafudagpt/catalog_pricing.go) 与 [商品价格刷新](../internal/modules/catalog/product/store/gormstore/product_store.go)。各入口保持相同锁顺序，按商品 ID 升序锁定涉及的商品，再按一致顺序锁 SKU、目录与版本。复核配置版本和受影响商品集合，冲突则回滚并有限重试。拒绝旧请求覆盖新目录。
3. 原子写入目录、SKU 成本、已配置标记、售价与商品最低可售展示价。新增组合先列为待选，不批量激活。价格未跨整元也更新成本。编辑表单仅接受允许修改的字段，锁内重算，杜绝旧表单把价格写回去。
4. 提交后刷新列表、详情、搜索及相关缓存。前台访问只读取已发布快照，不让一次商品访问触发多次上游计费或限流。手动同步返回受影响商品、成本变化、售价变化、待复核、停用和跳过原因统计。

## 4. 模块边界和数据模型

新增 `internal/modules/avanfinity/{domain,application,contract,infrastructure,transport}`。领域层负责状态迁移、金额与报价校验，应用层编排接口，`infrastructure/avanfinity` 封装 HTTP，`infrastructure/gormstore` 负责持久化，`transport/http` 只处理身份、请求和响应。跨模块用例放在 `internal/workflows/avanfinity/application`，依赖通过 `internal/bootstrap/avanfinity` 装配。

- 模块间仅引用对方 `contract`。为目录、下单条款、交易仓储、直充状态和客户端定义最小接口。应用层不引入 Gin、asynq 或 GORM。现有 Kafuda 的数字型订单和专用请求结构保留原样。
- 在 [订单仓储合同](../internal/modules/order/contract/store.go) 和 [事务实现](../internal/modules/order/infrastructure/gormstore/transaction.go) 增加新渠道绑定的仓储能力，同步补测试替身。涉及商品、订单、履约和通知的关联写入必须共享事务。
- SQLite 写池只有一个连接。设置、汇率、队列健康及上游 HTTP 均在事务外读取。锁内仅通过事务绑定的 store 查询和写入，按版本复核先前读取的配置。SQLite 和 PostgreSQL 均做条件更新、唯一约束及并发测试。

### 4.1 拟新增表与约束

| 表 | 关键字段和约束 | 用途 |
| --- | --- | --- |
| `avanfinity_settings` | `profile`、`config_version`、密钥版本引用、地址、产品、开关、预算与轮询策略 | 配置并发更新按版本校验。敏感值使用项目加密设置机制，回显仅有是否已配置和脱敏标识 |
| `avanfinity_catalogs` | `profile` 唯一、`pricing_version`、本地修订号、同步时间、到期时间、可持久化的套餐及卡产品摘要 | 保留撤销历史，区分上游价格版本和本地可售修订号 |
| `avanfinity_sku_bindings` | `sku_id` 唯一，商品与业务键联合唯一，含币种、地区、报价依据、确认版本、复核状态 | 与现有商品 SKU 关联。拒绝重复映射、跨商品复用及无依据的可售标记 |
| `avanfinity_recharges` | 履约子单 `order_id` 为主键，付款父单 ID、商业快照、当前尝试、阶段、原因、版本、完成时间、待通知标记 | 创建子单时一并写入，保存套餐、商户密钥版本引用、成本、成交价、费用规则、预算和销售币种 |
| `avanfinity_attempts` | 本地 ID、`(order_id, sequence)` 唯一、可空唯一 `active_order_id`、幂等键、`client_request_id`、可空上游 UUID、`revision`、支付及处理证据、`next_poll_at`、租约 | 同一子单只有一个有风险的有效尝试。商户命名空间内请求 ID、幂等键和非空 UUID 分别唯一。按待轮询时间建索引 |
| `avanfinity_budget_holds` | 尝试 ID 唯一、商户、币种、预占、已确认支出、释放状态、核对时间 | 防并发超预算。和站内用户钱包流水分开。超时不自动释放 |
| `avanfinity_webhook_events` | 配置与事件 ID 联合唯一，含事件类型、关联 UUID、版本、接收时间、处理状态 | 仅存最小化事件索引及补查任务，不存原始报文。未匹配事件可在建立绑定后重新关联 |

密钥版本需能继续定位原商户身份。按[开发者指南](https://www.avanfinity.com/developer#developer-guide)，停用或删除应用密钥会立即影响鉴权及待投递回调，旧密钥的资金操作归属不会转移。正常轮换先停止新意图，保留旧身份查单，待在途资金核清、事件补查完成后再停旧密钥。泄漏时优先撤销并转人工核对，禁止用新身份重下。日常停售只关本地销售开关。逻辑关闭插件时保留表及旧单读取能力。构建裁剪时，查询路径不能引用不存在的插件表。

### 4.2 隐私和授权前提

本地 OpenAPI 的 `GptPreflightInput` 和 `GptCreateOrderInput` 都要求 `credential`。Kafuda 的创建合同只含报价和引用，不能直接复用。规范没有声明可供本商城直接使用的委托授权跳转协议。预检令牌本身也不足以完成创建。

[统一对接手册第 8、13 节](https://www.avanfinity.com/docs/avanfinity-downstream-api.md) 区分调用方与上游服务的留存责任。上游描述了执行及限期恢复期间的加密留存，未给出本商城可向顾客承诺的具体时长。上线前需确认处理方、适用授权、恢复窗口及删除方式，前台说明不能用商城本地不落盘来承诺全链路零留存。

首期使用合成数据模拟账号确认和预检。实付前与供应商核实用户自主完成的托管授权或等效的限权、短时、单次授权方案及取消授权路径。把已确认的协议作为可替换适配器，绑定目标用户、订单、商户、套餐和有效期。没有安全授权方案时，前台保持停售，不向买家展示无法执行的操作。

- 商城不新增收集第三方密码、邮件验证码、完整会话、访问令牌或支付卡安全信息的表单。管理员协助页只读，不代替买家授权。授权取消或过期时，先确认尚未进入可能扣款的阶段。
- 预检令牌只允许短时单次使用，持久层至多保存不可逆摘要。禁止把敏感值放入 URL、浏览器存储、任务参数、访问日志、错误追踪、后台审计、通知和测试快照。认证及敏感响应设置 `Cache-Control: no-store`。
- 订单详情和 Webhook 可能包含邮箱、账单链接、卡片信息和验证链接。解析后只投影白名单字段。第三方账单链接不得当作平台电子发票下载地址。日志仅记录本地追踪号、阶段、耗时与脱敏错误分类。

## 5. 结算与履约流程

```mermaid
flowchart TD
    A[唯一 SKU 立即购买] --> B[生成付款父单与履约子单]
    B --> C{站内已支付}
    C -->|否| D[等待支付或正常关闭]
    C -->|是| E[买家确认账号]
    E --> F{预检和预算通过}
    F -->|否| G[停止提交并提示原因]
    F -->|是| H[持久化意图后提交一次]
    H -->|取得 UUID| I[查询原单]
    H -->|响应丢失| J[按请求标识核对]
    J -->|唯一且已核验| I
    J -->|无法确认| K[人工核对并冻结重付]
    I -->|未决| L[退避等待或本人验证]
    L --> I
    I -->|支付与到账均已确认| M[完成父子单并幂等通知]
    I -->|失败或证据冲突| K
    K -->|证明未付款且无未决风险| N[开放受控售后]
    K -->|获得新证据| I
```

### 5.1 从商品到已付款

1. **展示**　使用 [公开商品投影](../internal/modules/catalog/product/transport/http/public_view.go)，按当前可售组合展示最低价、套餐名称及库存状态。只公开 `gpt_direct`、允许展示的规格、价格和购买条件。目录过期、销售关闭、Worker 不可用、授权能力未就绪或组合待复核时禁购。
2. **预览**　对照 [订单校验](../internal/modules/order/application/order_service_validate.go) 增加独立条款解析。验证主站身份、商品购买类型、唯一有效 SKU、数量 1、无映射、无混合购物车、无渠道及分站代下单。会员和游客走各自已有校验，游客邮箱仅用于接收通知及查单，不推定为充值目标。
3. **创建**　在 [创建订单事务](../internal/modules/order/application/order_service.go) 复核 SKU 归属、启用状态、目录与配置版本、成本、售价和购买条件。预览后价格变化返回可翻译的重新确认提示，不静默按新价扣款。同一事务写入父订单、唯一子订单与直充快照。取消、过期及退款均不改变卡密或人工库存。
4. **站内收款**　沿用原有支付渠道、钱包、回调验签、风险控制、幂等和开票逻辑。[支付回调分派](../internal/modules/payment/application/payment_service_callback_dispatch.go) 排除新类型的人工及卡密任务。重复回调、迟到回调和刷新订单页都不能自动产生上游付款。未付款或已退款订单不得进入授权。
5. **进入直充**　买家通过父订单号访问。服务端校验订单归属、父子关系、已支付、未退款、唯一子单与唯一行、内部交付类型。业务以子单 ID 为准，禁止通过替换子单号跨用户发起操作。切换商品配置后仍按历史快照履约。

### 5.2 由预检进入创建

| 顺序 | 行为与校验 | 失败分支 |
| --- | --- | --- |
| A. 占用尝试 | 锁付款父单 → 履约子单 → 直充记录 → 当前尝试。检查未交付、无退款、无活跃尝试，在短事务内生成本地尝试号进入 `checking` | 并发点击返回现有状态。未完成授权不向供应商发起付款 |
| B. 预检 | 事务外处理已授权预检结果。验证是否为正常结果、有效期、目标账号、现有订阅、地区币种、`quotes[plan]`、`quoteErrors`、`upgradeCurrencies` 与金额范围 | 遇到挑战、同套餐有效期未满、升级币种冲突或无报价时停止。禁止自动换地区、换档或再次付费 |
| C. 锁定报价 | 选用本次对应套餐的 `quoteEstimatesUsd`，校验 `minorUnitExponent`、`amountMinor` 与 `amountMajor` 一致，复查费率版本、卡产品限制、成本、余额和预算 | 缺失美元估值、预检过期、费用变更或超限均不提交。已付款订单不能自动向买家补收差价 |
| D. 准备发送 | 在新事务内复核父子单和尝试版本，固定 `clientRequestId`、幂等键、非敏感业务摘要及预算占用，先提交 `submitting` 再进行一次上游写请求 | 提交事务失败不发请求。进入此阶段后宕机按可能已发送处理 |
| E. 绑定订单 | `GptCreateOrderInput` 固定本地快照套餐和目录报价版本。普通模式选 `cardId=0` 与 `autoCard`，不含 `externalCard`，关闭 `retryPolicy`。核对响应的 UUID、`clientRequestId`、套餐和价格版本 | 超时、断连、异常体、无法落库或绑定冲突进入待核对，保留占用，不换键重发 |
| F. 跟踪原单 | 保存原单 UUID 后安排主动查询。站内状态接口只读本地投影。轮询和通知均进入同一状态归并函数 | 查询失败退避。只有通过成功门槛才能完成，只有确认不存在二次支付风险才可释放 |

**预检的可付款判断**　按[手册的预检错误说明](https://www.avanfinity.com/docs/avanfinity-downstream-api.md)，即使 `code=0` 也要同时取得目标套餐的有效本币报价和美元估值，并排除该套餐的错误。优先根据 `quoteErrors[plan]` 定位目标原因，其次参考 `quoteError`，用本地白名单翻译。其他套餐缺价不应直接阻止已核实的目标套餐。遇到 `503 / GPT_PREFLIGHT_USD_QUOTE_UNAVAILABLE` 停止创建并提示稍后重新预检。

**原订阅币种冲突**　例如已购买固定地区的 SKU，但升级只能使用原订阅币种。仅展示 `upgradeCurrencies[plan]` 提供的已核实信息，不根据历史购买地推断。未付款时允许用户明确重选已开放组合并重新核价。已付款时保留原订单和历史快照，首期转客服处理，不改绑地区、套餐或自动补扣。

`autoCard` 报价应完整校验 `productCode`、`initAmount`、`expectedOpenFee`、`expectedInitialRechargeFee`、`openQuoteVersion`、`quoteCountry`、`quoteCurrency`、`quotedAmountUsd`。按首期独立用卡策略设置 `oneCardPerAccount=true`、`reuseExisting=false`，排除列表为空。独立开卡接口的 `count` 和用券规则不套入 `GptAutoCard`。套餐价格版本与开卡报价版本分别处理，不能互换。

### 5.3 状态映射与成功门槛

上游订单、站内收款、是否实际支付、是否已获得目标权益是四个不同事实。以下规则按风险优先，状态矛盾进入人工核对。内部新增状态由 Avanfinity 模块维护，公共投影与 [现有状态解析](../frontend/user/src/utils/directOrderStatus.ts) 兼容。

| 上游或本地事实 | 内部阶段 | 买家展示与操作 |
| --- | --- | --- |
| 未付款 | 等待本地收款 | 第一步「订单付款」，不能授权 |
| 已付款且尚未开始 | `awaiting_authorization` | 第二步「确认充值账号」。以能力字段区分授权方式，不显示其他渠道的输入表单 |
| 预检或提交中 | `checking` / `submitting` | 正在核对或提交，禁用重复操作 |
| `ready`、`queued`、`running`、`awaiting_card`、`funding_pending` | `processing` | 第三步「自动充值」，等待原单 |
| `pending`、`cancel_requested` 或支付结果不明 | `reconciling` | 显示正在核对，继续查原单，不新增付款 |
| `requires_action` | `requires_action` | 显示需要本人处理或联系客服。仅在获准的托管验证可用时显示临时入口，不代做验证 |
| `completed` 但 `targetConfirmed=false` 或证据不全 | `manual_review` | 「付款已确认，套餐到账待核实」仅限有付款证据，其余显示核对中。禁止自动退款、重付或显示已到账 |
| `declined`、`failed`、`failed_precharge`、`cancelled` | 先进入 `manual_review` | 复核所有尝试和资金记录后，符合售后条件才转 `manual_delivery`，买家统一显示人工处理中 |
| 满足下列全部成功条件 | `completed` | 充值完成，展示确认时间和「打开 ChatGPT」，停止动画和状态轮询 |
| 站内退款已确认 | `refunded` | 停止原有操作，迟到的支付或交付证据触发异常告警，不自动改回已完成 |

**首期自动完成条件**　原商户、原单 UUID、请求标识、套餐及当前尝试一致，未发生退款或其他交付。按手册和新版模型的共同约束，采用以下保守门槛，联调后再确认实际成功样例。

1. 业务和平台资金均已结束，详情中 `order.status=completed` 且 `operationStatus=SUCCEEDED`。
2. 付款和权益分别有证据，`payment.status=paid` 且 `payment.targetConfirmed=true`。
3. `processing.active=false` 且 `processing.status=finished`，没有部分付款、未核实的其他尝试或冲突证据。

仅观察到授权、开卡、`payment.submitted=true` 或成功通知，均继续核对。已确认到账但平台资金未结清的订单保留到账事实，后台单独标记待对账，禁止重复充值。对 `RECONCILE_REQUIRED`、矛盾结果或未知终态转人工复核。

**完成事务**　再次锁父单、子单、直充记录和当前尝试，校验版本及唯一交付记录，写入脱敏交付结果并通过商城原状态流更新父子单。累计消费、佣金、优惠核销和发票状态遵循现有业务触发点，不重复执行。事务内标记待通知，提交后发送完成邮件，失败可独立补投。通知失败不能回退已到账状态。

**续费提示**　`autoCancelRenewal` 是按 API Key 在创建时固定的策略，控制台变更只影响新单。结合 `willRenew`、`needsRenewalCancel` 和已核实结果生成提示。订阅已到账而续费未关闭时保留成功结果，另列「续费待处理」提醒和客服入口。未知时不承诺关闭，额度商品不展示订阅续费结论。首期不接任意账号取消续费、补交第三方会话及自动重付。

## 6. 查单、回调和异常恢复

### 6.1 后台任务

参考 [任务调度](../internal/app/jobs/service.go)、[Kafuda 消费器](../internal/app/jobs/consumer/consumer_kafuda.go) 与 [队列客户端](../internal/queue/client.go)，新增独立任务类型、健康心跳和并发限制。任务载荷只含本地 ID、配置引用及版本。所有时间用 UTC 存储，界面按本地时区展示。

**两层限流**　[统一对接手册第 3、8 节](https://www.avanfinity.com/docs/avanfinity-downstream-api.md) 列出密钥级分钟及 UTC 自然日配额，另列普通直充每账户每分钟最多预检 10 次、新建订单 5 次。将这些数字作为初始可配置上限，按商户实际配额取更严值。多实例和同一账户的多个密钥共享账户级计数，不能靠换密钥绕过。为原单查询留预算，目录刷新优先降频。超限在预检或发送前提示稍后操作，不把敏感授权内容排队。收到 429 优先服从响应的 `Retry-After`，当前规范为 60 秒，再加抖动。跨越发送边界的写请求仍遵循第 6.2 节。

| 任务 | 建议策略 | 宕机或限流后的处理 |
| --- | --- | --- |
| 刷新目录 | 初始建议每 30 分钟检查，TTL 60 分钟，手动和定时任务合并同配置的并发刷新 | 失败退避，不覆盖最近有效快照。过期停售，恢复后重算并复核 |
| 查已知订单 | 活跃期从 10 秒起，按配额退避并加抖动，按 `next_poll_at` 分批领取，超时租约允许接管 | 浏览器刷新只查商城。429 遵守 `Retry-After`，配置级熔断不影响其他渠道 |
| 扫描中断尝试 | 定期扫描租约过期的 `checking`、`submitting` 和长期未决订单 | 确认未跨发送边界的预检可回到等待授权。提交中断或失去 UUID 时转人工核对。超时阈值只触发告警 |
| 对账与通知 | 补投待发送邮件，核对迟到事件、预算占用、未决费用和最终权益 | 校验子单、尝试、版本及去重键。不得根据队列重试次数推断付款失败 |

### 6.2 创建结果丢失时的处置

1. **已有 UUID**　只用原商户配置查 `GET /gpt-direct/orders/{id}`，检查返回的请求标识、套餐和原尝试。查询失败保持未决。查不到、权限失败、切换密钥都不等于未扣款。
2. **未知 UUID**　用原商户的订单列表按页读取，限定查询次数和时间预算，在本地精确匹配服务器生成的 `clientRequestId`。匹配唯一后再查详情核对身份、套餐、版本和已有绑定。零条、多条、列表可见性不明或超预算均进入人工核对。禁止仅按邮箱、金额或下单时间关联。
3. **人工关联**　客服录入候选 UUID，后端按同样规则查证。查证在事务外执行，事务内复核当前尝试、父子单和唯一约束。成功后只恢复原单查询。审计记录操作员、时间、原因和脱敏证据。
4. **不可重放时**　上游要求同一请求复用原幂等键，但本地不保存敏感原文，无法在后台重构完全相同的原请求。首期禁用创建接口自动重试及 HTTP 客户端透明写重试。查询未命中不能换键补单。只有原尝试经确认无扣款、无在途操作、费用已核清并完成授权释放后，才可由买家重新确认新意图。

### 6.3 Webhook 只加速查单

主动轮询可独立运行。第二阶段可在商城现有 `/api` 前缀下增设 `POST /api/v1/webhooks/avanfinity/:profile`。核验公开路由分组、请求体限制、来源速率、代理转发及访问日志，不能使用商城支付回调处理器。

- 独立 Webhook Secret，按 `X-Avanfinity-Webhook-Timestamp` 的 Unix 秒校验，建议窗口 ±300 秒。使用未解析原始体计算 `HMAC-SHA256(secret, timestamp + "." + rawBody)`，与 `X-Avanfinity-Signature` 的 `v1` 十六进制摘要做常量时间比较。验签后才解析和落库。
- 校验 `X-Avanfinity-Webhook-Id` 与正文 `id`，按配置及稳定事件 ID 去重。当前事件 `apiVersion` 为 `2026-08-01`，与文档版本不同。只处理 `openai.direct.updated/progress/completed/failed/cancelled` 对应的五种完整事件及 `webhook.test`。测试事件不修改业务。
- `openai.direct.*` 需 `gpt:read`。生产接收地址必须是公网 HTTPS 443，直接到达接收器，不能发生重定向。按[手册第 10 节](https://www.avanfinity.com/docs/avanfinity-downstream-api.md)，平台连接超时 5 秒、请求总超时 10 秒。先持久化再在 5 秒内返回 2xx，查单由后台执行。
- `data.object` 对此事件族仅保证有 `eventId`，订单 UUID、快照和版本可能缺失。未关联事件暂存最小索引等待补查，禁止据此直接建单。新增兼容字段可忽略，未知事件不执行资金逻辑，不支持的信封版本拒绝并告警。
- 按手册的详细投递规则设计为首发加最多四轮重试，间隔约 2、4、8、16 秒。重试沿用事件 ID，但会重新签名和生成时间戳，每次都要验签。重复有效事件返回 2xx。不同事件 ID 指向同一结果时，再以子单、尝试及业务效果去重。永久错误可能提前进入 `DEAD`，由后台提示补查，人工重投事件不得重发付款。
- 正常轮换 Webhook Secret 时，手册建议最多保留旧值 15 秒供在途请求双验签，紧急泄漏立即拒绝旧值。手册对轮换期间未投递任务的描述有差异，切换 URL、权限或密钥后主动补查全部在途订单，不能依赖补投。
- 原单详情为最终依据。只在同一订单 UUID 内比较 `revision`，旧版丢弃、重复版本去重、同版本矛盾重查。旧订单版本可能为 0，需依靠串行查询、本地版本及终态保护。根订单与尝试分别比较，不能跨订单排序。

### 6.4 错误与资金保护

| 情况 | 处理要求 |
| --- | --- |
| 401、403、IP 或权限不符 | 停止对应配置的新提交，提示检查权限与固定出口，保留查单和告警，禁止自动改用其他密钥 |
| 400、409、422 或 `PRICE_CHANGED`、`PREFLIGHT_REQUIRED` | 区分校验失败、幂等冲突和报价过期。只有能证明未执行才回到重新核价或授权。409 不统一视为失败 |
| 408、断连、5xx、非 JSON、响应缺失 | 读请求可退避。已跨创建边界的请求全部按未决处理。413、415 记录协议异常，禁止输出原始请求 |
| `SPENDABLE_BALANCE_INSUFFICIENT`、预算不足 | 暂停受影响组合，商户补足或客服处理。禁止扣买家第二笔款或把总余额当可用余额 |
| `unknown`、`pending_verification`、`partially_paid`、已付款未确认权益 | 冻结重付、退款和强制完成入口，持续核对原单。未知枚举同样保守处理 |
| 已结束且明确未支付 | 需要 `processing` 已结束、支付证据为未提交或明确拒绝、无未决授权及其他尝试、商户费用逐项核清。`declined`、`failed_precharge`、`cancelled` 还要核对 `operationStatus=COMPENSATED`。对新版 `failed` 不推断已经补偿。客服可提出人工交付或售后，退款另按平台权限确认 |

退款校验覆盖普通退款、退钱包、人工退款、后台改状态、人工发货及直充专用接口。确认已收款、父子关系和金额一致、无既有退款或交付、当前尝试匹配。未提交订单可按平台原规则退款，已发起的订单必须通过上述核对。退款和履约共用锁顺序，先完成的一方阻止另一方，首期禁用自动退款与部分退款。游客没有可退用户钱包时不得虚构会员账户。

对账分别记录 `financials.subscriptionPayments`、`serviceFees`、`cardFunding`、`cardOpenFees`、`cardRechargeFees`。按尝试、币种及证据去重，标明 `held/released/charged/pending/unknown`。金额未知保留空值。卡内本金不重复计入已消费金额，关闭订单不代表开卡及充值费用已退回。实际支出与预计成本的差额单独展示。

## 7. 管理端与前台交互

### 7.1 管理端

| 页面 | 布局与行为 | 代码落点 |
| --- | --- | --- |
| 上游对接 → Avanfinity 直充 | 顶部显示运行模式、销售、实付、Worker、目录更新时间和阻断原因。下方分连接配置、商户预算、目录预览和异常队列。余额区分总额、风险锁定、可用额和截至时间。测试连接只展示检查结果，不自动保存或开启 | 新增 `AvanfinityDirect.vue`，复用 [Kafuda 配置页](../frontend/admin/src/views/admin/KafudaDirect.vue) 的组件和交互 |
| 商品编辑 → 交付类型 | 选中后隐藏卡密、人工库存、人工表单及进货映射。按套餐分组，显示三语名称、适用地区、币种、预计成本、商品默认溢价、SKU 覆盖值、最终售价、启用状态和复核原因 | [ProductEditModal.vue](../frontend/admin/src/views/admin/components/ProductEditModal.vue)、[交付类型标签](../frontend/admin/src/utils/fulfillment.ts) |
| 商品编辑 → 同步结果 | 显示新增、变价、下架和需复核数量。溢价输入区有「恢复继承」，0 和空值区别展示。变价时提示刷新，未保存表单不能覆盖新报价 | 复用商品编辑既有增量提交和校验模式。切换供应商清空未提交的目标渠道草稿，不修改历史绑定 |
| 订单管理 → 直充待核对 | 复用现有筛选并支持按渠道区分。会员、游客均可查到，显示已等待时长、最近查询时间和原因 | [Orders.vue](../frontend/admin/src/views/admin/Orders.vue)、后台订单查询条件 |
| 订单详情 → 直充记录 | 展示本地子单、请求 ID、上游 UUID、尝试序号、支付证据、权益确认、预计与实际费用、差额和下一步。按钮由服务端允许动作和权限共同决定 | [OrderDetailDialog.vue](../frontend/admin/src/views/admin/components/OrderDetailDialog.vue)、[后台订单处理](../internal/modules/order/transport/http/admin_handler.go) |

拟新增 `frontend/admin/src/views/admin/AvanfinityDirect.vue`。导航加入 [AdminLayout.vue](../frontend/admin/src/layouts/AdminLayout.vue)，注册 [后台路由](../frontend/admin/src/router/index.ts)，请求封装在 [admin.ts](../frontend/admin/src/api/admin.ts)。后台内部跳转交给路由器，原生后台链接使用 `adminUrl()`，兼容自定义管理前缀。

**拟新增商城后台 API**　下列路径相对 `/api/v1/admin`，由插件的 `RegisterAdminRoutes` 挂载。同步更新 `internal/authz/bootstrap.go` 的插件引入和 `BuiltinRoleSeeds()` 聚合结果，权限由 `RBACRules()` 声明。先检查 Casbin `keyMatch2` 通配覆盖，避免重复或放宽已有策略。

| 请求 | 角色 | 响应与限制 |
| --- | --- | --- |
| `GET /avanfinity/config` | integration | 非敏感配置、密钥是否已设置、版本、能力和阻断原因 |
| `PUT /avanfinity/config` | integration | 带版本保存，空密钥默认保持，替换需显式确认。配置热更新后旧 Worker 必须刷新版本 |
| `POST /avanfinity/config/test` | integration | 只读检查连接、目录、卡产品、余额读取和必要权限，单独标注未验证的写权限 |
| `GET /avanfinity/catalog` | operations、integration | 返回脱敏套餐、可售组合、预计成本、过期时间及修订号，不返回商户密钥和卡信息 |
| `POST /avanfinity/catalog/sync` | operations、integration | 合并重复请求，返回同步差异和失败原因。不得触发开卡、预检或实付 |
| `POST /orders/:id/avanfinity/reconcile` | support | 传履约子单 ID、当前 `attempt_id` 和可选候选 UUID，严格核对后查原单，禁止创建和手动伪造成功 |

现有 `/orders/:id/direct-reconcile` 在 Go 端使用 `ParseUint`，前端也限制纯数字。新渠道单独使用 UUID 校验，保留 Kafuda 旧接口。复用已有订单状态读取、退款和人工处理权限前，先把处理器按渠道分派。尚未适配的通用操作应明确拒绝。客服和财务按已有角色权限执行，异常核销保留操作记录。

### 7.2 买家页面与授权边界

- 商品详情沿用前台直充规格选择器和 Spotlight 的套餐卡。先选套餐，存在多个合法地区时才显示必要的适用范围及价格差异。后台维护展示名，同一套餐可统一名称。展示名不改变真实套餐或地区，用户确认后不得后台切换。
- [购买约束](../frontend/user/src/utils/directPurchase.ts)、[商品详情](../frontend/user/src/composables/useProductDetail.ts)、[结算](../frontend/user/src/composables/useCheckout.ts) 继续识别公开 `gpt_direct`。游客订单通知邮箱、查单密码与充值账号分开说明。会员、游客、后台协助页分别验证权限。
- 复用 [订单路由](../internal/modules/order/transport/http/routes.go) 的 `GET /orders/:order_no/direct-status`、`GET /guest/orders/:order_no/direct-status` 和管理员 `GET /admin/order-delivery/:order_no/direct-status`。状态仅返回阶段、更新时间、允许的下一步及必要的脱敏结果。游客凭证沿用现有校验，不扩展到查询字符串。
- 现有 `direct-authorize` 及 [前端请求](../frontend/user/src/api/order.ts) 以原渠道表单为前提。新增独立的买家确认动作及严格 DTO，建议会员和游客分别在原订单路径下新增 `POST .../direct-confirm`，仅接受本地一次性确认引用。按订单归属、使用期限、用途与当前尝试校验，复用现有限流和请求体保护。授权协议未定时仅做本地模拟，不在生产开放写入口。
- 扩展 [状态解析器](../frontend/user/src/utils/directOrderStatus.ts) 和 [状态组件](../frontend/user/src/components/DirectOrderStatus.vue)，新阶段增加 `awaiting_authorization` 和 `requires_action`，内部 `reconciling` 投影为处理中或待核对。新增 `action` 能力白名单，未识别的值禁止操作。原 `waiting_session` 仅留给已有协议，避免加载错误表单。
- [会员订单](../frontend/user/src/views/OrderDetail.vue) 和 [游客订单](../frontend/user/src/views/GuestOrderDetail.vue) 在父单摘要下只展示一次「订单付款 → 确认充值账号 → 自动充值」。保持进度连线、处理中反馈和完成后静止。页面刷新恢复状态，切换账号及订单时取消旧请求，结束时停止轮询。Spotlight 包装这两个页面，另检查 Vault、Atelier、Aurora 和默认模板的独立实现或回落。
- 简体、繁体、英文同步更新 `internal/i18n/messages.go`、`frontend/admin/src/i18n/index.ts` 及 `frontend/user/src/i18n/locales/{zh-CN,zh-TW,en-US}.json`。提示使用本地白名单文案，不透传供应商、内部账号、原始错误或请求体。

## 8. 开发顺序和验收

### 8.1 可独立合并的任务

| 编号 | 依赖 | 交付内容 | 完成标准 |
| --- | --- | --- | --- |
| AV01 | 无 | 从本地规范提取必要字段和枚举，建立脱敏模拟网关、契约测试及异常样例 | 断网可跑，涵盖正常、挑战、缺字段、重复通知、支付未知、部分支付和权益待核实 |
| AV02 | AV01 | 类型常量、插件装配、独立表、版本化配置、加密、总开关、后台权限 | 已有数据库可升级，空配置启动正常，关停时不访问供应商。原商品无需回填 |
| AV03 | AV02 | 目录与价格源适配、商户卡限制、汇率、预算模型、同步事务及 Worker 健康 | 只读测试不发资金请求，模拟多 SKU 自动定价，价格缺失和超时安全停售 |
| AV04 | AV03 | 管理端页面、商品编辑、SKU 复核和公开投影 | 运营可建品和修改溢价，成本和售价只读。保存、刷新和前台列表价格一致 |
| AV05 | AV04 | 预览与创建事务、快照、支付分派、无库存约束、会员及游客权限 | 隔离环境可以支付模拟单，重复回调不创建上游订单，未付款不能开始直充 |
| AV06 | AV05 | 授权适配器、预检、占用、提交、查单、成功事务和通知 | 用合成账号跑通成功链路，并发、重启和创建结果丢失不重复付款 |
| AV07 | AV06 | 异常列表、UUID 核对、退款保护、费用明细、报警与可选 Webhook | 轮询单独可完成履约，乱序回调不回退终态，已付款未确认权益不能重付或退款 |
| AV08 | AV05–AV07 | 三语前台进度、会员及游客订单、后台协助只读、模板和移动端 | 父单仅一处进度，完成后动画停止。旧渠道表单、原商品结算和发票下载不回归 |
| AV09 | AV01–AV08 | 双数据库、队列、权限、全栈包、关闭和回滚演练，核实第 9 节条件 | 有测试证据、未决订单处理人和可验证的停用路径，真实资金开通另行确认 |

### 8.2 必测用例

| 测试组 | 场景 | 断言 |
| --- | --- | --- |
| 插件隔离 | 全关闭、仅 Avanfinity、仅原渠道、并存、缺密钥、Redis 不可用 | 不影响原渠道服务，关闭时无新销售或新增资金意图，历史订单可读 |
| 目录 | 两套餐三地区但仅两种有效组合，重复键、卡产品受限、价格为空、版本回退、下架再恢复 | 仅两个候选通过核验，撤销后须复核，不能出现默认成本 0、跨渠道 SKU 覆盖或过期报价成交 |
| 历史样本 | 208 个历史地区、7 个可选地区，同 BIN 不同产品，Pro 展示倍率与键名不一致，商户等级变更 | 只从有效目录选择，不能合并卡产品、按文案猜档位或照抄历史费率。未证实支持的套餐留待复核 |
| 金额 | 第 3 节表格、0 位和 3 位小数币种、初充费进位、服务费精度溢出、汇率过期、优惠后低于允许范围 | 十进制结果可复算，未决预算按配置隔离，成本与余额不重复抵扣 |
| 资金精度 | 将 22.0890 USD 写入、读回和累计 1,000 次，检查初充 21.01 USD 时的进位 | 两种数据库累计 22,089.0000 USD，第二例手续费 0.1891 USD，后台显示与账本一致 |
| 限流与协议 | 同一账户两个实例和多个密钥，模拟每分钟第 11 次预检、第 6 次新下单，分别构造三类 202 响应 | 超额时不派发，查单仍有预留配额。普通直充只查订单 UUID，不将其传给其他查询接口 |
| 多端一致性 | 两个管理页面改价与同步并发、旧结算页提交、修改商品供应商、旧订单重新打开 | 版本冲突明确提示，旧单按原快照处理。价格变化需确认，未跨整元也能查到新成本 |
| 购买与鉴权 | 会员、允许和禁止游客、非本人、伪造子单号、管理员只读、混购、分站、渠道、数量 2 | 仅授权主体及允许入口通过。无库存扣减、无越权、无下游导出 |
| 预检与提交 | 挑战、同套餐未到期、币种不符、超预算、两标签同时确认、预检后崩溃、提交后超时 | 每个有效意图最多一次创建发送，无法排除扣款时不再次派发 |
| 查单与回调 | 202 后等待、重复 429、旧版本 0、无效签名、乱序、通知先于响应、缺 UUID、查到多个候选 | 只认核验过的原单，旧事件不能回退成功。未知订单进入可查的待核对列表 |
| 回调恢复 | 同事件 ID 重新签名、不同事件 ID 触发相同结果、端点重定向、密钥轮换、投递进入 DEAD | 区分事件去重和业务去重，通知丢失可由轮询恢复，查单和完成邮件不触发第二次扣款 |
| 交付证据 | 业务已完成且资金成功但权益未确认、权益到账但平台资金未结、续费关闭未确认 | 前两种阻止自动结算和重付，第三种单独提示续费状态，不回退已确认的权益 |
| 状态与并发 | 已付未确认、部分付款、取消返回 200 或 202、已补偿但付款未知、失败且有开卡费、普通退款与完成同时提交 | 不能仅凭 2xx 判断取消成功，不自动退款或重付。至多一份交付和一份完成通知，不允许退款与完成同时生效 |
| 数据保护 | 扫描数据库、浏览器存储、队列、日志、错误追踪、Webhook 持久化和通知 | 仅有允许的业务投影，不出现密钥、第三方登录资料、完整账号、敏感链接或上游原文 |
| 回归 | Kafuda、Quefa、人工、卡密、优惠活动、发票、虚拟卡模拟、三语、浅深色及窄屏 | 现有自动成本同步与溢价不变，既有数字型核对正常。游客待核对可筛选，页面无重复进度 |

### 8.3 实施阶段的验证命令

- 后端运行 `gofmt -l $(git ls-files '*.go')`、`go vet ./...`、`go test ./...`。Windows 命令行长度受限时对相同文件集合分批运行格式检查。重点覆盖 `internal/architecture`、`internal/app/httpserver/rbac_coverage_test.go`、订单事务和插件集成测试。SQLite、PostgreSQL 和 Redis 使用隔离实例，不读生产数据。
- 前端通过 Corepack 固定 pnpm 10.34.3。分别进入 `frontend/admin` 和 `frontend/user`，各执行 `pnpm run test`、`pnpm run build`。按 [实际打包说明](../README.md) 额外运行后台 `pnpm run build:fullstack`，将两个产物分别放入 `internal/web/dist/admin` 与 `internal/web/dist/user`，执行 `go build -tags release,fullstack ./cmd/server`。
- 验证自定义管理路径、主站模板及 375px 移动端，保存建品、价格变化、授权等待、人工核对和完成页的脱敏截图。结束后只清理本次生成的产物和进程。本文档阶段无需连接上游或执行真实交易。

## 9. 灰度、停用和上线前确认

### 9.1 开关和部署顺序

| 开关或模式 | 初始值 | 行为 |
| --- | --- | --- |
| `enabled` | 关闭 | 隐藏新建入口、禁用新业务。保留受权限保护的配置入口、历史订单和恢复任务 |
| `mode` | `mock` | 模拟仅允许隔离环境及测试订单。只读联调使用 `read_only`。两种模式都不能创建真实订单或完成生产订单 |
| `sales_enabled` | 关闭 | 控制新销售。关闭后商品不可新购，旧单不被删除或自动退款 |
| `live_writes_enabled` | 关闭 | `live` 模式下仍需单独开启真实写入。关闭后阻止新增上游付款，包括老订单首次提交，已发出的交易继续查询 |
| `webhook_enabled` | 关闭 | 关闭回调仍可轮询。未配置独立密钥时不接受事件 |

1. **兼容发布**　先部署增量表、内部类型识别、读取和退款保护，禁用新渠道。多实例环境先确保所有 API、Worker 和管理前端均可识别该类型，避免旧进程按人工或卡密处理。用历史订单回归 Kafuda 和 Quefa。
2. **模拟验收**　用隔离主站、模拟收款和模拟网关执行第 8 节。模拟事件不能写入生产订单、真实钱包或通知队列。
3. **只读联调**　核实 HTTPS 地址、套餐、商户卡、费率、余额、限流和目录更新。保存与规范的字段差异，不能因只读检查成功自动开放真实销售。
4. **受控试单**　第 9.2 节确认完毕并获得明确实付授权后，限定测试会员、商品、SKU、预算和并发，只开放内部试单。普通顾客和游客仍不可购买。核对上游、商户资金及平台交付后，再逐步开放公开销售和游客入口。白名单、预算、开关在后端创建及派发前都要校验。
5. **监测与回退**　监控目录年龄、无有效成本 SKU 数、Worker 心跳、预检失败率、创建未绑定数、最老未决时长、预算差额、重复事件及通知积压。发现重复付款风险、异常成本或权限泄漏立即停止新销售和新增支付，继续核对原单。已有待支付单停止新发起支付，迟到回调仍按原支付规则入账并进入人工队列。保留表、密钥版本和任务。存在新类型订单时，只回退到可识别这些订单的兼容版本，不删表或换供应商。

### 9.2 待联调问题及未解决时的处理

| 待确认 | 验收证据 | 未解决时 |
| --- | --- | --- |
| 当前商户是否获准用于商城下游销售、处理用户数据和使用目标商品？ | 核实渠道授权范围、账户及资金隔离、结算凭据和售后责任，按实际商户留档。会员或邀请返利页面不能证明转售权限 | 先做隔离模拟和已获授权的只读检查 |
| 供应商是否支持用户本人完成、可撤回的短时限权授权？预检和创建怎样绑定同一用户？ | 经确认的授权协议、失效与取消样例、无敏感留存测试 | 只做模拟与只读目录，不收集第三方凭据 |
| 地区与套餐有哪些真实可售组合？允许持久化哪种定价数据？`expectedAmountMinor` 的币种精度及税费口径是什么？ | 书面口径及至少两个不同币种样例，含缺价和下架 | 缺依据的组合保持不可售，不缓存历史参考报价 |
| 已明确开卡公式与服务费回传字段。仍需核实服务费单位、额外费项、资金缓冲、剩余本金、普通订单自动开卡的附加权限及支出上限 | 商户权限清单、各费项与余额变动对照，覆盖成功、失败、拒绝和资金冻结 | 缺少可验证的支出边界时禁用真实创建 |
| 创建成功但响应丢失时，列表的可见延迟、请求号匹配、幂等有效期、原密钥更换后的查询边界是什么？ | 供应商测试环境的断连、唯一找回、冲突和密钥轮换演练 | 保持人工核对，不以未找到为由重付 |
| 成功但权益待核实、需要验证、取消中、续费未关闭、部分支付场景如何收口？ | 脱敏原单快照和处理结果，确认 `payment`、`processing`、`retry`、`financials` 组合 | 禁止自动完成或自动退款，逐单核对 |
| Webhook 的实际事件、版本、重试次数和密钥轮换期间的投递行为是否符合预期？ | 用独立测试密钥完成测试事件、重复、乱序、失效签名及轮换补查验证 | 保持 Webhook 关闭，依赖轮询 |

**首个可交付版本**　运营可以在隔离环境创建 Avanfinity 商品、同步模拟价格、预览不同溢价、下模拟单、查看直充进度并处理异常。生产默认关闭。直至上表影响实付的项目均有证据，真实创建能力保持关闭。
