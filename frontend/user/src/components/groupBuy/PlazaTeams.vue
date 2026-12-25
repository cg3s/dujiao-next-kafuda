<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Clock3, RefreshCw, Search, UsersRound } from 'lucide-vue-next'
import { useGroupTime } from '@/composables/useGroupTime'
import { useLocalized } from '@/composables/useProduct'
import { joinRuleKey, maxReward, type Group } from '@/utils/groupBuy'
import { campaignRoute, plazaPath } from '@/utils/groupBuyLink'
import GroupFaces from './GroupFaces.vue'

const props = defineProps<{
  teams: Group[]
  detail: boolean
  busy: boolean
  loading: boolean
  error: string
  more: boolean
}>()
const emit = defineEmits<{ pick: [team: Group]; load: [reset: boolean] }>()
const { t } = useI18n()
const { countdown, deadline } = useGroupTime()
const { getLocalizedText } = useLocalized()
const focused = computed(() => props.detail && !props.more && props.teams.length <= 1 && !props.error)
</script>

<template>
  <section class="relative" :aria-label="t('groupBuy.recruiting')" :aria-busy="loading">
    <div class="flex items-center justify-between gap-3" :class="{ 'absolute right-0 top-0': focused }">
      <h2 v-if="!focused" class="text-lg font-bold">{{ t('groupBuy.recruiting') }}</h2>
      <button type="button" class="inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-full text-sm text-muted-foreground hover:text-foreground"
        :aria-label="t('groupBuy.refresh')" :disabled="loading || busy" @click="emit('load', true)">
        <RefreshCw class="size-4" :class="{ 'motion-safe:animate-spin': loading }" aria-hidden="true" />
        <span v-if="!focused">{{ t('groupBuy.refresh') }}</span>
      </button>
    </div>

    <p v-if="error" role="alert" class="py-3 text-sm text-destructive">{{ error }}</p>
    <div v-else-if="focused && !teams.length" class="flex flex-col items-center px-2 pb-5 pt-3 text-center">
      <div aria-hidden="true" class="relative mb-4 grid size-16 place-items-center rounded-full bg-emerald-500/10 text-emerald-700 dark:text-emerald-300">
        <UsersRound class="size-8" />
        <span class="absolute -right-1 bottom-0 grid size-6 place-items-center rounded-full bg-emerald-600 text-white ring-2 ring-card">
          <Search class="size-3.5" />
        </span>
      </div>
      <h2 role="status" class="text-balance text-lg font-bold sm:text-xl">{{ t('groupBuy.noMatches') }}</h2>
      <p class="mt-2 text-pretty text-sm text-muted-foreground">{{ t('groupBuy.noMatchesHint') }}</p>
      <div class="mt-5 flex flex-wrap justify-center gap-3">
        <RouterLink :to="plazaPath" class="inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-5 text-sm font-semibold text-background hover:opacity-90">
          {{ t('groupBuy.otherDeals') }}<ArrowRight class="size-4" aria-hidden="true" />
        </RouterLink>
        <slot />
      </div>
    </div>
    <template v-else>
      <div class="divide-y">
        <article v-for="team in teams" :key="team.id" class="flex flex-wrap items-center gap-x-5 gap-y-3"
          :class="focused ? 'flex-col pb-5 pt-3 text-center' : 'py-4'">
          <GroupFaces :count="team.count" :size="team.size" />
          <div class="min-w-0" :class="{ 'flex-1 basis-36': !focused }">
            <RouterLink v-if="!detail" :to="campaignRoute(team.offer.campaign_id)" class="mb-1 block break-words font-bold hover:underline">
              {{ getLocalizedText(team.offer.names) || team.offer.name }}
            </RouterLink>
            <strong :class="focused ? 'text-lg sm:text-xl' : 'text-sm'">
              {{ t('groupBuy.seatsLeft', { count: team.size - team.count }) }}
            </strong>
            <span v-if="team.paid_count != null && team.delivered_count != null" class="ml-2 text-xs text-muted-foreground">
              {{ t('groupBuy.verifiedProgress', { paid: team.paid_count, delivered: team.delivered_count }) }}
            </span>
            <span v-if="team.previous_rules" class="ml-2 inline-block rounded-lg bg-secondary px-2 py-1 text-xs">
              {{ t('groupBuy.previousRules') }}
            </span>
            <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm" :class="{ 'justify-center': focused }">
              <time :datetime="team.expires_at" :title="deadline(team.expires_at)" class="inline-flex items-center gap-1.5 tabular-nums text-muted-foreground">
                <Clock3 class="size-4" aria-hidden="true" />{{ t('groupBuy.remaining', { time: countdown(team.expires_at) }) }}
              </time>
              <span class="font-semibold text-emerald-700 dark:text-emerald-400">
                {{ t('groupBuy.maxMember', { amount: maxReward(team.offer, 'member') }) }}
              </span>
            </div>
            <p class="mt-2 text-pretty text-sm text-muted-foreground">{{ t(joinRuleKey(team.offer)) }}</p>
          </div>
          <div class="flex flex-wrap justify-center gap-3" :class="{ 'mt-2': focused }">
            <button type="button" :disabled="busy || loading" class="inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-5 text-sm font-semibold text-background hover:opacity-90 disabled:opacity-50"
              @click="emit('pick', team)">
              {{ t('groupBuy.view') }}<ArrowRight class="size-4" aria-hidden="true" />
            </button>
            <slot v-if="focused" />
          </div>
        </article>
      </div>
    </template>
    <div v-if="!focused && (more || $slots.default)" class="flex flex-wrap items-center justify-center gap-3 border-t py-3">
      <button v-if="more && !error" type="button" :disabled="busy || loading" class="min-h-11 px-4 text-sm font-semibold hover:underline" @click="emit('load', false)">
        {{ t('groupBuy.loadMore') }}
      </button>
      <slot />
    </div>
  </section>
</template>
