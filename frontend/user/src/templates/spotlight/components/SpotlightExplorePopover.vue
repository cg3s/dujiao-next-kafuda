<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-120 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-[9990] flex items-start justify-center bg-black/15 px-4 pt-[84px] backdrop-blur-[2px]"
        @click.self="emit('close')"
      >
        <div
          role="dialog"
          aria-modal="true"
          :aria-label="t('spotlight.nav.exploreTitle')"
          class="sp-card w-full max-w-[660px] overflow-hidden shadow-[var(--sp-shadow-float)]"
        >
          <!-- Header -->
          <div class="flex items-center justify-between gap-3 border-b border-border px-5 py-3.5">
            <span class="text-xs font-semibold text-foreground">{{ t('spotlight.nav.exploreTitle') }}</span>
            <span class="font-mono text-[11px] text-muted-foreground">
              {{ t('spotlight.nav.exploreCount', { count: products.length }) }}
            </span>
          </div>

          <!-- Grouped Non-Empty Category Products -->
          <div class="max-h-[min(62vh,460px)] space-y-5 overflow-y-auto px-5 py-4">
            <div v-for="group in groupedProducts" :key="group.key" class="space-y-2">
              <div class="flex items-center justify-between px-1 text-[11px] font-medium text-muted-foreground">
                <span>{{ group.label }}</span>
                <span class="font-mono">{{ group.items.length }}</span>
              </div>

              <div class="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                <button
                  v-for="item in group.items"
                  :key="item.slug"
                  type="button"
                  class="flex items-center gap-3 rounded-[14px] border px-3 py-2.5 text-left transition-all"
                  :class="isSelected(item.slug)
                    ? 'border-hairline-strong bg-secondary/75'
                    : 'border-transparent hover:border-border hover:bg-secondary/45'"
                  @mouseenter="emit('hoverProduct', item.slug)"
                  @focus="emit('hoverProduct', item.slug)"
                  @click="emit('selectProduct', item.slug)"
                >
                  <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] border border-border bg-card p-1.5">
                    <img
                      v-if="item.image"
                      v-adaptive-icon
                      :src="item.image"
                      alt=""
                      class="h-full w-full object-contain"
                    />
                    <span v-else class="text-[11px] font-bold text-foreground/80">{{ item.monogram }}</span>
                  </div>

                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-[13px] font-semibold text-foreground">{{ item.title }}</span>
                      <span class="shrink-0 font-mono text-xs tabular-nums text-muted-foreground">
                        {{ item.priceLabel }}
                      </span>
                    </div>
                    <div v-if="item.subtitle" class="mt-0.5 truncate text-[11px] text-muted-foreground">
                      {{ item.subtitle }}
                    </div>
                  </div>
                </button>
              </div>
            </div>
          </div>

          <!-- Footer -->
          <div class="flex items-center justify-between gap-3 border-t border-border bg-secondary/25 px-5 py-3 text-xs">
            <span class="text-muted-foreground">{{ t('spotlight.nav.exploreHint') }}</span>
            <button
              type="button"
              class="inline-flex shrink-0 items-center gap-1 font-semibold text-foreground transition-opacity hover:opacity-75"
              @click="emit('viewAll')"
            >
              <span>{{ t('spotlight.nav.viewAllCatalog') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight } from 'lucide-vue-next'
import { useLocalized } from '../../../composables/useProduct'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import {
  buildSpotlightMonogram,
  spotlightStartingPrice,
  extractSpotlightSubtitle,
} from '../utils/spotlightShowcase'

const props = defineProps<{
  open: boolean
  products: any[]
  categories: any[]
  selectedSlug: string
}>()

const emit = defineEmits<{
  close: []
  selectProduct: [slug: string]
  hoverProduct: [slug: string]
  viewAll: []
}>()

const { t } = useI18n()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()

const isSelected = (slug: string) =>
  Boolean(slug) && slug.toLowerCase() === String(props.selectedSlug || '').trim().toLowerCase()

const groupedProducts = computed(() => {
  const catOrder = new Map<number, { key: string; label: string; order: number; items: any[] }>()
  props.categories.forEach((cat: any, idx: number) => {
    const id = Number(cat?.id || 0)
    if (id > 0) {
      catOrder.set(id, {
        key: `cat-${id}`,
        label: getLocalizedText(cat?.name) || String(cat?.slug || ''),
        order: idx,
        items: [],
      })
    }
  })

  const uncategorized: any[] = []

  for (const raw of props.products) {
    const title = getLocalizedText(raw?.title) || String(raw?.slug || '')
    const image =
      getFirstImageUrl(raw?.images) || (raw?.category?.icon ? getImageUrl(raw.category.icon) : '')
    const { price, hasMultiple } = spotlightStartingPrice(raw)
    const basePrice = formatPrice(price, siteCurrency.value)
    const entry = {
      slug: String(raw?.slug || ''),
      title,
      subtitle: extractSpotlightSubtitle(getLocalizedText(raw?.description), 44),
      image,
      monogram: buildSpotlightMonogram(title),
      priceLabel: hasMultiple ? `${basePrice} ${t('spotlight.products.startingFrom')}` : basePrice,
    }

    const catId = Number(raw?.category_id || raw?.category?.id || 0)
    if (catId > 0) {
      if (!catOrder.has(catId)) {
        catOrder.set(catId, {
          key: `cat-${catId}`,
          label: getLocalizedText(raw?.category?.name) || t('spotlight.nav.allProducts'),
          order: 9999,
          items: [],
        })
      }
      catOrder.get(catId)!.items.push(entry)
    } else {
      uncategorized.push(entry)
    }
  }

  const result = Array.from(catOrder.values())
    .filter((g) => g.items.length > 0)
    .sort((a, b) => a.order - b.order)

  if (uncategorized.length > 0) {
    result.push({
      key: 'uncategorized',
      label: t('spotlight.nav.allProducts'),
      order: 10000,
      items: uncategorized,
    })
  }

  return result
})

const onKeydown = (event: KeyboardEvent) => {
  if (props.open && event.key === 'Escape') {
    emit('close')
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>
