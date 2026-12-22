<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { groupBuyAPI } from '@/api/groupBuy'
import { lotteryAPI } from '@/api/lottery'
import { provideLotteryEntry, useLotteryEntry } from '@/composables/useLotteryEntry'
import { usePointsSummary } from '@/composables/usePointsSummary'
import type { RebateBarFeed } from '@/composables/useRebateBar'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import SpotlightRebateDock from '@/templates/spotlight/components/SpotlightRebateDock.vue'
import { plazaPath } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'
import { earningRules } from '@/utils/points'
import { rebateAmount, rebateCopy, rebateInvitation } from '@/utils/rebateBar'
import HomeActivityCard from './HomeActivityCard.vue'

const props = defineProps<{ rebateFeed?: RebateBarFeed | null }>()
const { t, locale } = useI18n()
const route = useRoute()
const app = useAppStore()
const auth = useUserAuthStore()
const active = computed(() => route.name === 'home' && !!app.config && !app.isResellerTenant && !isMemberView())
const showTeam = ref(false)
const chances = useLotteryEntry()?.chances ?? provideLotteryEntry(() => auth.token, lotteryAPI.getEntry, () => active.value)
const { summary } = usePointsSummary(() => active.value)
const pointsHint = computed(() => earningRules(summary.value).some(rule => rule.kind === 'checkin')
  ? t('home.activities.checkin') : t('home.activities.points'))
const rebate = computed(() => {
  const feed = props.rebateFeed
  if (!feed || feed.settings.spotlight?.mode !== 'activity') return null
  const invite = feed.settings.spotlight.invite_enabled !== false
  if (!feed.items.length && !invite) return null
  const copy = (key: 'title' | 'earned' | 'share') => rebateCopy(feed.settings, locale.value, key)
  return {
    feed,
    title: copy('title') || t(invite ? 'personalCenter.tabs.affiliate' : 'home.rebate.title'),
    earned: copy('earned') || t('home.rebate.earned'),
    share: copy('share') || t('home.rebate.share'),
    path: rebateInvitation(feed.settings).path,
  }
})
const count = computed(() => [showTeam.value, chances.value !== null, summary.value?.enabled, rebate.value].filter(Boolean).length)

// A team can still have seats after the last new group's budget was reserved.
watch(active, async (enabled, _, cleanup) => {
  showTeam.value = false
  if (!enabled) return
  let current = true
  cleanup(() => { current = false })
  try {
    const offers = await groupBuyAPI.offers()
    if (!current || !offers.enabled) return
    if (offers.items?.length) {
      showTeam.value = true
    } else if (offers.public_enabled) {
      const groups = await groupBuyAPI.find({ page: 1, page_size: 1 })
      if (current) showTeam.value = !!groups.items?.length
    }
  } catch { /* Other activities and checkout stay available. */ }
}, { immediate: true })
</script>

<template>
  <div v-if="active && count" class="activity-row">
    <nav class="activity-grid" :data-count="count" :lang="locale" :aria-label="t('home.activities.label')">
      <RouterLink v-if="showTeam" :to="plazaPath">
        <HomeActivityCard kind="team" :title="t('groupBuy.plaza')">{{ t('groupBuy.plazaTeaser') }}</HomeActivityCard>
      </RouterLink>
      <RouterLink v-if="chances !== null" to="/lottery">
        <HomeActivityCard kind="lottery" :title="t('lottery.navLabel')">
          {{ chances > 0 ? t('lottery.ticket.remaining', { count: chances }) : t('home.activities.lottery') }}
        </HomeActivityCard>
      </RouterLink>
      <RouterLink v-if="summary?.enabled" :to="auth.isAuthenticated ? '/me/points' : '/promotions/points'">
        <HomeActivityCard kind="points" :title="t('points.title')">{{ pointsHint }}</HomeActivityCard>
      </RouterLink>
      <SpotlightRebateDock v-if="rebate?.feed.items.length" :feed="rebate.feed" :side="false">
        <template #trigger="{ entry, index, rotating }">
          <HomeActivityCard kind="rebate" :title="rebate.title">
            <Transition name="earning" mode="out-in" :css="rotating">
              <span v-if="entry" :key="entry.alias + index" class="flex min-w-0 items-baseline gap-1 tabular-nums">
                <span class="truncate">{{ entry.alias }} <span class="earned">{{ rebate.earned }}</span></span>
                <strong class="max-w-[62%] shrink-0 truncate text-emerald-700 dark:text-emerald-300">{{ rebateAmount(entry, locale) }}</strong>
              </span>
            </Transition>
          </HomeActivityCard>
        </template>
      </SpotlightRebateDock>
      <RouterLink v-else-if="rebate" :to="rebate.path">
        <HomeActivityCard kind="rebate" :title="rebate.title">{{ rebate.share }}</HomeActivityCard>
      </RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.activity-row { container-type: inline-size; min-width: 0; }
.activity-grid { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 14px; }
.activity-grid > a { min-width: 0; border-radius: 16px; }
@container (max-width: 157px) {
  .earned { display: none; }
}
@container (max-width: 899px) {
  .activity-grid { gap: 10px; }
  .activity-grid[data-count="4"] { grid-auto-flow: row; grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 629px) {
  .activity-grid { gap: 8px; }
  .activity-grid[data-count="3"] { grid-auto-flow: row; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .activity-grid[data-count="3"] > :last-child { grid-column: 1 / -1; }
}
@media (prefers-reduced-motion: no-preference) {
  .earning-enter-active, .earning-leave-active { transition: opacity .18s; }
  .earning-enter-from, .earning-leave-to { opacity: 0; }
}
</style>
