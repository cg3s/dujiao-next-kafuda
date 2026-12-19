import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { CartItem } from './cart'
import type { GroupOrder } from '../utils/groupBuy'

export const useBuyNowStore = defineStore('buyNow', () => {
    const item = ref<CartItem | null>(null)
    const group = ref<GroupOrder | null>(null)

    const hasItem = computed(() => item.value !== null)

    const setItem = (newItem: CartItem, order: GroupOrder | null = null) => {
        group.value = order
        item.value = { ...newItem }
    }

    const clear = () => {
        group.value = null
        item.value = null
    }

    return {
        item,
        group,
        hasItem,
        setItem,
        clear,
    }
})
