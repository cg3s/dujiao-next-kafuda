<template>
  <section v-if="categories.length || spotlightVisible" class="au-container au-reveal mt-12">
    <div class="mb-5 flex flex-wrap items-end justify-between gap-2">
      <div>
        <h2 class="text-xl font-extrabold tracking-tight text-foreground">{{ t('aurora.bento.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('aurora.bento.subtitle') }}</p>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-5">
      <!-- Category Bento Cards -->
      <RouterLink
        v-for="cat in visibleCategories"
        :key="cat.id"
        :to="cat.slug ? `/categories/${cat.slug}` : '/products'"
        class="au-card au-card-hover flex flex-col justify-between p-4"
      >
        <div>
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2.5 min-w-0">
              <img
                v-if="cat.icon"
                v-adaptive-icon
                :src="getImageUrl(cat.icon)"
                :alt="cat.name"
                class="h-8 w-8 shrink-0 rounded-lg border border-border bg-secondary object-contain p-1"
              />
              <span
                v-else
                class="grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-primary/10 text-xs font-bold text-primary"
              >
                {{ cat.name.slice(0, 1).toUpperCase() }}
              </span>
              <h3 class="truncate text-sm font-bold text-foreground">{{ cat.name }}</h3>
            </div>
            <ArrowUpRight class="h-4 w-4 shrink-0 text-muted-foreground" />
          </div>

          <div class="mt-3 flex items-baseline justify-between gap-2">
            <span class="text-xs text-muted-foreground">{{ t('aurora.bento.productCount', { count: cat.productCount }) }}</span>
            <span v-if="cat.minPrice !== null" class="font-mono text-xs font-bold text-emerald-600 dark:text-emerald-400">
              {{ t('aurora.bento.fromPrice', { price: formatPrice(cat.minPrice, currency) }) }}
            </span>
          </div>
        </div>

        <div v-if="cat.tags.length" class="mt-3 flex flex-wrap gap-1">
          <span
            v-for="tag in cat.tags"
            :key="tag"
            class="rounded-md bg-secondary px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
          >
            {{ tag }}
          </span>
        </div>
      </RouterLink>

      <!-- Optional Dark Spotlight Card -->
      <component
        :is="spotlightIsInternal ? 'RouterLink' : 'a'"
        v-if="spotlightVisible"
        :to="spotlightIsInternal ? spotlightHref : undefined"
        :href="!spotlightIsInternal ? spotlightHref : undefined"
        :target="!spotlightIsInternal ? '_blank' : undefined"
        :rel="!spotlightIsInternal ? 'noopener noreferrer' : undefined"
        class="relative flex flex-col justify-between overflow-hidden rounded-2xl border border-amber-400/30 bg-gradient-to-br from-[#131826] via-[#1b1f30] to-[#111521] p-4 text-white shadow-lg transition-transform hover:-translate-y-0.5"
        :class="visibleCategories.length < 4 ? 'sm:col-span-2 lg:col-span-2' : ''"
      >
        <div>
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              <span
                v-if="spotlightBadge"
                class="rounded-full bg-amber-400/20 px-2 py-0.5 text-[10px] font-bold text-amber-300 ring-1 ring-amber-400/40"
              >
                {{ spotlightBadge }}
              </span>
              <h3 class="truncate text-sm font-extrabold text-white">{{ spotlightTitle }}</h3>
            </div>
            <ArrowUpRight class="h-4 w-4 shrink-0 text-amber-300" />
          </div>

          <p v-if="spotlightSubtitle" class="mt-1.5 text-xs text-slate-300 line-clamp-2">{{ spotlightSubtitle }}</p>

          <div v-if="spotlightTiers.length" class="mt-3 grid grid-cols-3 gap-1.5">
            <div
              v-for="(tier, idx) in spotlightTiers"
              :key="idx"
              class="rounded-lg border border-white/10 bg-white/5 px-2 py-1.5"
            >
              <div class="truncate text-[10px] text-slate-400">{{ resolveAuroraLocalized(tier.label, locale) }}</div>
              <div class="mt-0.5 truncate font-mono text-[11px] font-bold text-amber-300">{{ tier.price }}</div>
            </div>
          </div>
        </div>

        <div v-if="spotlightTags.length" class="mt-3 flex flex-wrap gap-1">
          <span
            v-for="(tag, idx) in spotlightTags"
            :key="idx"
            class="rounded-md bg-white/10 px-1.5 py-0.5 text-[10px] font-medium text-slate-200"
          >
            {{ resolveAuroraLocalized(tag, locale) }}
          </span>
        </div>
      </component>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight } from 'lucide-vue-next'
import { getImageUrl } from '../../../utils/image'
import type { AuroraBentoSpotlightConfig } from '../utils/auroraConfig'
import { isSafeAuroraHref, resolveAuroraLocalized } from '../utils/auroraConfig'
import type { AuroraBentoCategoryCard } from '../utils/pricingMatrix'

const props = defineProps<{
  categories: AuroraBentoCategoryCard[]
  spotlight?: AuroraBentoSpotlightConfig
  locale: string
  currency: string
  formatPrice: (amount: unknown, currency: string) => string
}>()

const { t } = useI18n()

const spotlightHref = computed(() => {
  const raw = String(props.spotlight?.href || '').trim()
  return isSafeAuroraHref(raw) ? raw : ''
})
const spotlightIsInternal = computed(() => spotlightHref.value.startsWith('/'))
const spotlightTitle = computed(() => resolveAuroraLocalized(props.spotlight?.title, props.locale, ''))
const spotlightSubtitle = computed(() => resolveAuroraLocalized(props.spotlight?.subtitle, props.locale, ''))
const spotlightBadge = computed(() => resolveAuroraLocalized(props.spotlight?.badge, props.locale, ''))
const spotlightTiers = computed(() => Array.isArray(props.spotlight?.tiers) ? props.spotlight!.tiers!.slice(0, 3) : [])
const spotlightTags = computed(() => Array.isArray(props.spotlight?.tags) ? props.spotlight!.tags!.slice(0, 4) : [])
const spotlightVisible = computed(() => Boolean(props.spotlight?.enabled && spotlightTitle.value && spotlightHref.value))

const visibleCategories = computed(() => props.categories.slice(0, spotlightVisible.value ? 4 : 5))
</script>
