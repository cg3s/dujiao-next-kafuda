<script lang="ts">
interface ActivityBarCache {
  key: string
  showTeam?: boolean
  pointsEnabled?: boolean
  pointsCheckin?: boolean
}

// Cache only lightweight activity-bar booleans across Home remounts for the
// same session so returning to Home renders all cards together with zero flash.
let activityBarCache: ActivityBarCache | null = null

function readActivityCache(key: string): ActivityBarCache | null {
  return activityBarCache && activityBarCache.key === key ? activityBarCache : null
}

function writeActivityCache(key: string, patch: Partial<Omit<ActivityBarCache, 'key'>>) {
  activityBarCache = {
    ...(activityBarCache && activityBarCache.key === key ? activityBarCache : { key }),
    ...patch,
  }
}
</script>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupBuyAPI } from '@/api/groupBuy'
import { lotteryAPI } from '@/api/lottery'
import { useHomeActivitiesVisible } from '@/composables/useHomeActivitiesVisible'
import { provideLotteryEntryContext, useLotteryEntry } from '@/composables/useLotteryEntry'
import { usePointsSummary } from '@/composables/usePointsSummary'
import type { RebateBarFeed } from '@/composables/useRebateBar'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import SpotlightRebateDock from '@/templates/spotlight/components/SpotlightRebateDock.vue'
import { plazaPath } from '@/utils/groupBuyLink'
import { earningRules } from '@/utils/points'
import { rebateAmount, rebateCopy, rebateInvitation } from '@/utils/rebateBar'
import HomeActivityCard from './HomeActivityCard.vue'

const props = withDefaults(defineProps<{ rebateFeed?: RebateBarFeed | null; variant?: 'cards' | 'pills' | 'menu' }>(), {
  variant: 'cards',
})
const { t, locale } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const active = useHomeActivitiesVisible(props.variant === 'menu' ? 'menu' : 'home')
const emit = defineEmits<{ navigate: [] }>()
const sessionKey = computed(() => `${auth.token || ''}|${app.isResellerTenant ? '1' : '0'}`)
const initialCache = readActivityCache(sessionKey.value)

const showTeam = ref(initialCache?.showTeam ?? false)
const teamResolved = ref(initialCache?.showTeam !== undefined)
const cachedPoints = ref<{ enabled: boolean; checkin: boolean } | null>(
  initialCache?.pointsEnabled !== undefined
    ? { enabled: initialCache.pointsEnabled, checkin: !!initialCache.pointsCheckin }
    : null,
)
const lottery = useLotteryEntry() ?? provideLotteryEntryContext(() => auth.token, lotteryAPI.getEntry, () => active.value)
const chances = lottery.chances
const { summary, resolved: pointsResolved } = usePointsSummary(() => active.value)

const pointsEnabled = computed(() => (summary.value ? summary.value.enabled : (cachedPoints.value?.enabled ?? false)))
const pointsCheckin = computed(() => (
  summary.value
    ? earningRules(summary.value).some(rule => rule.kind === 'checkin')
    : (cachedPoints.value?.checkin ?? false)
))
const pointsHint = computed(() => {
  if (props.variant === 'pills') {
    return pointsCheckin.value ? t('home.activities.pills.checkin') : t('home.activities.pills.points')
  }
  return pointsCheckin.value ? t('home.activities.checkin') : t('home.activities.points')
})
const teamHint = computed(() => (
  props.variant === 'pills' ? t('home.activities.pills.team') : t('groupBuy.plazaTeaser')
))
const lotteryHint = computed(() => (
  props.variant === 'pills' ? t('home.activities.pills.lottery') : t('home.activities.lottery')
))

watch(sessionKey, (key) => {
  const cached = readActivityCache(key)
  if (cached) {
    showTeam.value = cached.showTeam ?? false
    teamResolved.value = cached.showTeam !== undefined
    cachedPoints.value = cached.pointsEnabled !== undefined
      ? { enabled: cached.pointsEnabled, checkin: !!cached.pointsCheckin }
      : null
  } else {
    showTeam.value = false
    teamResolved.value = false
    cachedPoints.value = null
  }
})

watch(summary, (data) => {
  if (!data) return
  const checkin = earningRules(data).some(rule => rule.kind === 'checkin')
  cachedPoints.value = { enabled: data.enabled, checkin }
  writeActivityCache(sessionKey.value, { pointsEnabled: data.enabled, pointsCheckin: checkin })
})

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
const count = computed(() => [showTeam.value, chances.value !== null, pointsEnabled.value, rebate.value].filter(Boolean).length)
const ready = computed(() => teamResolved.value && (pointsResolved.value || cachedPoints.value !== null) && lottery.resolved.value)

// A team can still have seats after the last new group's budget was reserved.
watch([active, sessionKey], async ([enabled, key], _, cleanup) => {
  if (!enabled) {
    showTeam.value = false
    teamResolved.value = true
    return
  }
  const hasCached = readActivityCache(key)?.showTeam !== undefined
  if (!hasCached) {
    showTeam.value = false
    teamResolved.value = false
  }
  let current = true
  cleanup(() => { current = false })
  let nextShow = false
  try {
    const offers = await groupBuyAPI.offers()
    if (!current) return
    if (offers.enabled) {
      if (offers.items?.length) {
        nextShow = true
      } else if (offers.public_enabled) {
        const groups = await groupBuyAPI.find({ page: 1, page_size: 1 })
        if (!current) return
        nextShow = !!groups.items?.length
      }
    }
    showTeam.value = nextShow
    writeActivityCache(key, { showTeam: nextShow })
  } catch { /* Other activities and checkout stay available. */ }
  finally {
    if (current) teamResolved.value = true
  }
}, { immediate: true, flush: 'sync' })
</script>

<template>
  <div v-if="active && ready && count" class="activity-row" :class="{ 'activity-menu-row': variant === 'menu' }">
    <nav :class="variant === 'menu' ? 'activity-menu' : variant === 'pills' ? 'activity-pills' : 'activity-grid'" :data-count="count" :lang="locale" :aria-label="t('home.activities.label')">
      <RouterLink v-if="showTeam" :to="plazaPath" @click="emit('navigate')">
        <HomeActivityCard :variant="variant" kind="team" :title="t('groupBuy.plaza')">{{ teamHint }}</HomeActivityCard>
      </RouterLink>
      <RouterLink v-if="chances !== null" to="/lottery" @click="emit('navigate')">
        <HomeActivityCard :variant="variant" kind="lottery" :title="t('lottery.navLabel')" :badge="chances > 0 ? (chances > 99 ? '99+' : String(chances)) : undefined">
          {{ chances > 0 ? t('lottery.ticket.remaining', { count: chances }) : lotteryHint }}
        </HomeActivityCard>
      </RouterLink>
      <RouterLink v-if="pointsEnabled" :to="auth.isAuthenticated ? '/me/points' : '/promotions/points'" @click="emit('navigate')">
        <HomeActivityCard :variant="variant" kind="points" :title="t('points.title')">{{ pointsHint }}</HomeActivityCard>
      </RouterLink>
      <SpotlightRebateDock v-if="rebate?.feed.items.length" :feed="rebate.feed" :side="false">
        <template #trigger="{ entry, index, rotating }">
          <HomeActivityCard :variant="variant" kind="rebate" :title="rebate.title">
            <Transition name="earning" mode="out-in" :css="rotating">
              <span v-if="entry" :key="entry.alias + index" class="flex min-w-0 items-baseline gap-1 tabular-nums">
                <span class="truncate">{{ entry.alias }} <span class="earned">{{ rebate.earned }}</span></span>
                <strong class="max-w-[62%] shrink-0 truncate text-emerald-700 dark:text-emerald-300">{{ rebateAmount(entry, locale) }}</strong>
              </span>
            </Transition>
          </HomeActivityCard>
        </template>
      </SpotlightRebateDock>
      <RouterLink v-else-if="rebate" :to="rebate.path" @click="emit('navigate')">
        <HomeActivityCard :variant="variant" kind="rebate" :title="rebate.title">{{ rebate.share }}</HomeActivityCard>
      </RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.activity-row { container-type: inline-size; min-width: 0; }
.activity-menu-row { container-type: normal; }
.activity-menu { display: flex; align-items: center; gap: 2px; }
.activity-menu > a, .activity-menu > :deep(button) { display: inline-flex; min-height: 36px; align-items: center; padding: 0 10px; border-radius: 9999px; }
.activity-menu > a:hover, .activity-menu > a.router-link-active, .activity-menu > :deep(button:hover) { background: var(--ui-bg-soft); }
@media (max-width: 1023px) {
  .activity-menu { flex-direction: column; align-items: stretch; gap: 0; }
  .activity-menu > a, .activity-menu > :deep(button) { padding: 10px 16px; border-radius: 8px; }
}
.activity-grid { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 14px; }
.activity-grid > a { min-width: 0; border-radius: 16px; }
.activity-pills { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 8px; }
@media (min-width: 640px) {
  .activity-pills { gap: 10px; }
}
.activity-pills > a { min-width: 0; border-radius: 9999px; }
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
