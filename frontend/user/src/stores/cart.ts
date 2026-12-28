import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import { isSingleItemDirectType } from '../utils/directPurchase.ts'
import { currentUserToken, isMemberView, viewedMember } from '../utils/memberView.ts'

interface SyncedCartItem {
    product_id: number
    sku_id: number
    quantity: number
    unit_price: string | number
    fulfillment_type: string
    product: { slug: string; title: Record<string, string>; images?: string[]; purchase_type: string }
}

export interface CartItem {
    productId: number
    skuId?: number
    skuCode?: string
    skuSpecValues?: Record<string, any>
    skuManualStockTotal?: number
    skuManualStockLocked?: number
    skuManualStockSold?: number
    skuAutoStockAvailable?: number
    skuUpstreamStock?: number
    skuStockStatus?: string
    skuStockDisplayMode?: string
    skuStockDisplay?: string
    skuStockRangeMin?: number
    skuStockRangeMax?: number
    skuStockQuantityHidden?: boolean
    skuStockEnforced?: boolean
    skuStockSnapshotAt?: string
    slug: string
    title: any
    priceAmount: string
    wholesalePrices?: Array<{ sku_id?: number; sku_code?: string; min_quantity: number; unit_price: string | number }>
    image?: string
    quantity: number
    minPurchaseQuantity?: number
    maxPurchaseQuantity?: number
    purchaseType?: string
    fulfillmentType?: string
    invoiceEnabled?: boolean
    // Selection only. The invoice premium and tax are quoted by checkout for the whole order.
    businessQuote?: boolean
    chatgptBillingEnabled?: boolean
    manualFormSchema?: any
    paymentChannelIds?: number[]
}

const normalizeSkuId = (value: unknown) => {
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return 0
    const integerValue = Math.trunc(numberValue)
    return integerValue > 0 ? integerValue : 0
}

export const cartIdentity = (item: Pick<CartItem, 'productId' | 'skuId'>) => `${item.productId}:${normalizeSkuId(item.skuId)}`

export const isDirectCartItem = (item: CartItem) => isSingleItemDirectType(item.fulfillmentType)

// A stale or malformed direct selection must never fall back to another item.
export const cartCheckoutItems = (items: CartItem[], directKey?: unknown) =>
    directKey === undefined
        ? items.filter(item => !isDirectCartItem(item))
        : items.filter(item => isDirectCartItem(item) && cartIdentity(item) === directKey)

const normalizeOptionalStockNumber = (value: unknown, allowUnlimited = false): number | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return undefined
    const integerValue = Math.floor(numberValue)
    if (allowUnlimited && integerValue === -1) return -1
    return Math.max(integerValue, 0)
}

const normalizeOptionalBoolean = (value: unknown): boolean | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    return Boolean(value)
}

const normalizeOptionalString = (value: unknown): string | undefined => {
    if (value === undefined || value === null) return undefined
    const text = String(value).trim()
    return text || undefined
}

const normalizeOptionalLimitNumber = (value: unknown): number | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return undefined
    const integerValue = Math.floor(numberValue)
    if (integerValue <= 0) return undefined
    return integerValue
}

// 兜底将数量收敛到 [min, max] 区间，确保 store 内数据始终合法。
// UI 层（ProductDetail / Cart 等）应在调用前根据 min/max 给用户提示，避免出现"数量被静默抬升"的体验。
const clampCartQuantity = (quantity: number, maxPurchaseQuantity?: number, minPurchaseQuantity?: number) => {
    const lowerBound = minPurchaseQuantity && minPurchaseQuantity > 0 ? minPurchaseQuantity : 1
    const normalizedQuantity = Math.max(lowerBound, Math.floor(Number(quantity) || lowerBound))
    if (!maxPurchaseQuantity || maxPurchaseQuantity <= 0) {
        return normalizedQuantity
    }
    return Math.min(normalizedQuantity, maxPurchaseQuantity)
}

const loadCartItems = (): CartItem[] => {
    const raw = localStorage.getItem('cart_items')
    if (!raw) return []
    try {
        const parsed = JSON.parse(raw)
        if (!Array.isArray(parsed)) return []
        return parsed
            .map((item) => {
                if (!item || typeof item !== 'object') return null
                const row = item as any
                const productId = Number(row.productId)
                if (!Number.isFinite(productId) || productId <= 0) return null
                return {
                    ...(item as CartItem),
                    productId: Math.trunc(productId),
                    skuId: normalizeSkuId(row.skuId),
                    invoiceEnabled: (row.invoiceEnabled ?? row.invoice_enabled) !== false,
                    businessQuote: row.businessQuote === true && (row.invoiceEnabled ?? row.invoice_enabled) !== false,
                    chatgptBillingEnabled: normalizeOptionalBoolean(row.chatgptBillingEnabled ?? row.chatgpt_billing_enabled),
                    skuManualStockTotal: normalizeOptionalStockNumber(row.skuManualStockTotal ?? row.sku_manual_stock_total, true),
                    skuManualStockLocked: normalizeOptionalStockNumber(row.skuManualStockLocked ?? row.sku_manual_stock_locked),
                    skuManualStockSold: normalizeOptionalStockNumber(row.skuManualStockSold ?? row.sku_manual_stock_sold),
                    skuAutoStockAvailable: normalizeOptionalStockNumber(row.skuAutoStockAvailable ?? row.sku_auto_stock_available, true),
                    skuUpstreamStock: normalizeOptionalStockNumber(row.skuUpstreamStock ?? row.sku_upstream_stock, true),
                    skuStockStatus: normalizeOptionalString(row.skuStockStatus ?? row.sku_stock_status),
                    skuStockDisplayMode: normalizeOptionalString(row.skuStockDisplayMode ?? row.sku_stock_display_mode),
                    skuStockDisplay: normalizeOptionalString(row.skuStockDisplay ?? row.sku_stock_display),
                    skuStockRangeMin: normalizeOptionalStockNumber(row.skuStockRangeMin ?? row.sku_stock_range_min),
                    skuStockRangeMax: normalizeOptionalStockNumber(row.skuStockRangeMax ?? row.sku_stock_range_max),
                    skuStockQuantityHidden: normalizeOptionalBoolean(row.skuStockQuantityHidden ?? row.sku_stock_quantity_hidden),
                    skuStockEnforced: normalizeOptionalBoolean(row.skuStockEnforced ?? row.sku_stock_enforced),
                    skuStockSnapshotAt: normalizeOptionalString(row.skuStockSnapshotAt ?? row.sku_stock_snapshot_at),
                    minPurchaseQuantity: normalizeOptionalLimitNumber(row.minPurchaseQuantity ?? row.min_purchase_quantity),
                    maxPurchaseQuantity: normalizeOptionalLimitNumber(row.maxPurchaseQuantity ?? row.max_purchase_quantity),
                } as CartItem
            })
            .filter(Boolean) as CartItem[]
    } catch (error) {
        console.error('Failed to parse cart items', error)
        return []
    }
}

export const useCartStore = defineStore('cart', () => {
    const viewing = isMemberView()
    const items = ref<CartItem[]>(viewing ? [] : loadCartItems())
    const syncedCartFailed = ref(false)
    if (viewing) watch(viewedMember, () => { items.value = [] })

    // A browser's local cart belongs to its regular shopper and is never merged.
    const loadSyncedCart = async (read: () => Promise<SyncedCartItem[]>) => {
        if (!viewing || !currentUserToken()) return
        try {
            const rows = await read()
            if (!currentUserToken()) return
            items.value = rows.map(row => ({
                productId: row.product_id, skuId: row.sku_id, quantity: row.quantity,
                priceAmount: String(row.unit_price), fulfillmentType: row.fulfillment_type,
                slug: row.product.slug, title: row.product.title, image: row.product.images?.[0],
                purchaseType: row.product.purchase_type,
            }))
        } catch {
            syncedCartFailed.value = true
        }
    }

    const totalItems = computed(() => items.value.reduce((sum, item) => sum + item.quantity, 0))

    const persist = () => {
        if (viewing) return
        localStorage.setItem('cart_items', JSON.stringify(items.value))
    }

    const addItem = (item: CartItem, quantity = 1) => {
        if (viewing) return
        const normalizedItem: CartItem = {
            ...item,
            businessQuote: item.businessQuote === true && item.invoiceEnabled !== false,
            productId: Math.trunc(Number(item.productId)),
            skuId: normalizeSkuId(item.skuId),
            skuManualStockTotal: normalizeOptionalStockNumber(item.skuManualStockTotal, true),
            skuManualStockLocked: normalizeOptionalStockNumber(item.skuManualStockLocked),
            skuManualStockSold: normalizeOptionalStockNumber(item.skuManualStockSold),
            skuAutoStockAvailable: normalizeOptionalStockNumber(item.skuAutoStockAvailable, true),
            skuUpstreamStock: normalizeOptionalStockNumber(item.skuUpstreamStock, true),
            skuStockStatus: normalizeOptionalString(item.skuStockStatus),
            skuStockDisplayMode: normalizeOptionalString(item.skuStockDisplayMode),
            skuStockDisplay: normalizeOptionalString(item.skuStockDisplay),
            skuStockRangeMin: normalizeOptionalStockNumber(item.skuStockRangeMin),
            skuStockRangeMax: normalizeOptionalStockNumber(item.skuStockRangeMax),
            skuStockQuantityHidden: normalizeOptionalBoolean(item.skuStockQuantityHidden),
            skuStockEnforced: normalizeOptionalBoolean(item.skuStockEnforced),
            skuStockSnapshotAt: normalizeOptionalString(item.skuStockSnapshotAt) || new Date().toISOString(),
            minPurchaseQuantity: isDirectCartItem(item) ? 1 : normalizeOptionalLimitNumber(item.minPurchaseQuantity),
            maxPurchaseQuantity: isDirectCartItem(item) ? 1 : normalizeOptionalLimitNumber(item.maxPurchaseQuantity),
        }
        const qty = clampCartQuantity(quantity, normalizedItem.maxPurchaseQuantity, normalizedItem.minPurchaseQuantity)
        const identity = cartIdentity(normalizedItem)
        const existing = items.value.find((entry) => cartIdentity(entry) === identity)
        if (existing) {
            existing.quantity = clampCartQuantity(existing.quantity + qty, normalizedItem.maxPurchaseQuantity, normalizedItem.minPurchaseQuantity)
            existing.slug = normalizedItem.slug
            existing.title = normalizedItem.title
            existing.priceAmount = normalizedItem.priceAmount
            existing.wholesalePrices = normalizedItem.wholesalePrices
            existing.image = normalizedItem.image
            existing.minPurchaseQuantity = normalizedItem.minPurchaseQuantity
            existing.maxPurchaseQuantity = normalizedItem.maxPurchaseQuantity
            existing.purchaseType = normalizedItem.purchaseType
            existing.fulfillmentType = normalizedItem.fulfillmentType
            existing.invoiceEnabled = normalizedItem.invoiceEnabled
            existing.businessQuote = normalizedItem.businessQuote
            existing.chatgptBillingEnabled = normalizedItem.chatgptBillingEnabled
            existing.manualFormSchema = normalizedItem.manualFormSchema
            existing.skuId = normalizedItem.skuId
            existing.skuCode = normalizedItem.skuCode
            existing.skuSpecValues = normalizedItem.skuSpecValues
            existing.skuManualStockTotal = normalizedItem.skuManualStockTotal
            existing.skuManualStockLocked = normalizedItem.skuManualStockLocked
            existing.skuManualStockSold = normalizedItem.skuManualStockSold
            existing.skuAutoStockAvailable = normalizedItem.skuAutoStockAvailable
            existing.skuUpstreamStock = normalizedItem.skuUpstreamStock
            existing.skuStockStatus = normalizedItem.skuStockStatus
            existing.skuStockDisplayMode = normalizedItem.skuStockDisplayMode
            existing.skuStockDisplay = normalizedItem.skuStockDisplay
            existing.skuStockRangeMin = normalizedItem.skuStockRangeMin
            existing.skuStockRangeMax = normalizedItem.skuStockRangeMax
            existing.skuStockQuantityHidden = normalizedItem.skuStockQuantityHidden
            existing.skuStockEnforced = normalizedItem.skuStockEnforced
            existing.skuStockSnapshotAt = normalizedItem.skuStockSnapshotAt
        } else {
            items.value.push({
                ...normalizedItem,
                quantity: qty,
            })
        }
        persist()
    }

    const updateQuantity = (productId: number, quantity: number, skuId?: number) => {
        if (viewing) return
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        const target = items.value.find((entry) => cartIdentity(entry) === identity)
        if (!target) return
        const qty = clampCartQuantity(quantity, target.maxPurchaseQuantity, target.minPurchaseQuantity)
        target.quantity = qty
        persist()
    }

    const patchItem = (productId: number, skuId: number | undefined, patch: Partial<CartItem>) => {
        if (viewing) return
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        const target = items.value.find((entry) => cartIdentity(entry) === identity)
        if (!target) return
        Object.assign(target, patch)
        if (target.invoiceEnabled === false) target.businessQuote = false
        target.productId = Math.trunc(Number(target.productId))
        target.skuId = normalizeSkuId(target.skuId)
        target.skuManualStockTotal = normalizeOptionalStockNumber(target.skuManualStockTotal, true)
        target.skuManualStockLocked = normalizeOptionalStockNumber(target.skuManualStockLocked)
        target.skuManualStockSold = normalizeOptionalStockNumber(target.skuManualStockSold)
        target.skuAutoStockAvailable = normalizeOptionalStockNumber(target.skuAutoStockAvailable, true)
        target.skuUpstreamStock = normalizeOptionalStockNumber(target.skuUpstreamStock, true)
        target.skuStockStatus = normalizeOptionalString(target.skuStockStatus)
        target.skuStockDisplayMode = normalizeOptionalString(target.skuStockDisplayMode)
        target.skuStockDisplay = normalizeOptionalString(target.skuStockDisplay)
        target.skuStockRangeMin = normalizeOptionalStockNumber(target.skuStockRangeMin)
        target.skuStockRangeMax = normalizeOptionalStockNumber(target.skuStockRangeMax)
        target.skuStockQuantityHidden = normalizeOptionalBoolean(target.skuStockQuantityHidden)
        target.skuStockEnforced = normalizeOptionalBoolean(target.skuStockEnforced)
        target.skuStockSnapshotAt = normalizeOptionalString(target.skuStockSnapshotAt)
        target.minPurchaseQuantity = normalizeOptionalLimitNumber(target.minPurchaseQuantity)
        target.maxPurchaseQuantity = normalizeOptionalLimitNumber(target.maxPurchaseQuantity)
        persist()
    }

    const removeItem = (productId: number, skuId?: number) => {
        if (viewing) return
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        items.value = items.value.filter((entry) => cartIdentity(entry) !== identity)
        persist()
    }

    const removeItems = (selection: CartItem[]) => {
        if (viewing) return
        const keys = new Set(selection.map(cartIdentity))
        items.value = items.value.filter(item => !keys.has(cartIdentity(item)))
        persist()
    }

    return {
        items,
        loadSyncedCart,
        syncedCartFailed,
        totalItems,
        addItem,
        updateQuantity,
        patchItem,
        removeItem,
        removeItems,
    }
})
