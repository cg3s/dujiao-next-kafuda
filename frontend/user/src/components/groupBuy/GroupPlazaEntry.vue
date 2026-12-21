<template>
  <div v-if="visible">
    <RouterLink :to="plazaPath" class="group flex min-h-14 items-center gap-3 rounded-2xl border border-indigo-500/20 bg-indigo-500/7 px-3 py-2 text-indigo-800 transition-colors hover:bg-indigo-500/12 sm:px-5 dark:text-indigo-200">
      <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-indigo-600 text-white">
        <UsersRound class="size-5" aria-hidden="true" />
      </span>
      <span class="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-3 gap-y-0.5">
        <strong class="text-sm font-semibold sm:text-base">{{ t('groupBuy.plaza') }}</strong>
        <span class="text-xs text-foreground/80 sm:text-sm">{{ t('groupBuy.plazaTeaser') }}</span>
      </span>
      <ArrowRight class="size-5 shrink-0 motion-safe:transition-transform motion-safe:group-hover:translate-x-1" aria-hidden="true" />
    </RouterLink>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, UsersRound } from 'lucide-vue-next'
import { groupBuyAPI } from '@/api/groupBuy'
import { useAppStore } from '@/stores/app'
import { plazaPath } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'

const { t } = useI18n()
const route = useRoute()
const app = useAppStore()
const visible = ref(false)

// Spotlight also renders Home on product detail, and list mode reuses it for catalog routes.
watch(() => route.name === 'home' && !!app.config && !app.isResellerTenant && !isMemberView(), async (active, _, cleanup) => {
  visible.value = false
  if (!active) return
  let current = true
  cleanup(() => { current = false })
  try {
    const offers = await groupBuyAPI.offers()
    if (!current || !offers.enabled) return
    if (offers.items?.length) {
      visible.value = true
    } else if (offers.public_enabled) {
      // An open team can still have seats after reserving the last of the campaign budget.
      const groups = await groupBuyAPI.find({ page: 1, page_size: 1 })
      if (current) visible.value = !!groups.items?.length
    }
  } catch { /* The storefront remains usable when the optional promotion is unavailable. */ }
}, { immediate: true })
</script>
