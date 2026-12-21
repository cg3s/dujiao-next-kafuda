<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Sparkles, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'
import { useLocalized } from '@/composables/useProduct'
import { maxReward, teamSize, type Offer } from '@/utils/groupBuy'
import GroupRules from './GroupRules.vue'
import PlazaShare from './PlazaShare.vue'
import illustration from '@/assets/group-plaza.svg'

const props = defineProps<{ offer?: Offer; privateOnly: boolean; joinOnly: boolean }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const leader = computed(() => props.offer && maxReward(props.offer, 'leader'))
const member = computed(() => props.offer && maxReward(props.offer, 'member'))
const size = computed(() => props.offer && teamSize(props.offer))
</script>

<template>
  <header class="hero relative isolate flex items-center overflow-hidden rounded-[28px] px-5 py-7 text-white sm:p-9 lg:px-11" :class="{ mint: privateOnly }">
    <div class="relative z-10 w-full md:w-[62%]">
      <div class="flex min-h-11 items-center pr-[29%] md:min-h-0 md:pr-0">
        <span class="inline-flex max-w-full items-center gap-2 rounded-2xl border border-white/20 bg-white/10 px-3 py-1.5 text-xs font-semibold sm:text-sm">
          <span class="size-2 shrink-0 rounded-full bg-lime-300" />
          <span class="min-w-0 break-words">{{ offer ? getLocalizedText(offer.names) || offer.name : t('groupBuy.kicker') }}</span>
        </span>
      </div>
      <h1 class="mt-4 text-balance text-[clamp(1.65rem,4.25vw,2.9rem)] font-extrabold leading-tight tracking-tight text-white">
        <template v-if="!offer">{{ t('groupBuy.together') }}<span class="text-lime-200">{{ t('groupBuy.balance') }}</span></template>
        <template v-else-if="privateOnly">{{ t('groupBuy.inviteTitle') }}</template>
        <template v-else>{{ t(joinOnly ? 'groupBuy.memberUpTo' : 'groupBuy.leaderUpTo') }} <span class="text-lime-200">¥{{ joinOnly ? member : leader }}</span></template>
      </h1>
      <div class="mt-3 text-pretty text-sm leading-relaxed text-white/95 sm:text-base">
        <template v-if="offer">
          <p v-if="privateOnly">{{ t('groupBuy.privateRewards', { leader, member }) }}</p>
          <p v-else-if="!joinOnly">{{ t('groupBuy.publicRewards', { member, size }) }}</p>
          <p>{{ t(privateOnly ? 'groupBuy.friendOnly' : 'groupBuy.independent') }}</p>
        </template>
        <template v-else>
          <p>{{ t('groupBuy.independent') }}</p>
          <p>{{ t('groupBuy.intro') }}</p>
        </template>
      </div>
      <div class="mt-5 flex flex-wrap items-center gap-x-5 gap-y-1">
        <PlazaShare :offer="offer" variant="hero" />
        <DialogRoot>
          <DialogTrigger type="button" class="inline-flex min-h-11 items-center gap-0.5 text-sm font-semibold hover:underline">
            {{ t('groupBuy.rules') }}<ChevronRight class="size-4" />
          </DialogTrigger>
          <DialogPortal>
            <DialogOverlay class="fixed inset-0 z-[10000] bg-black/50 backdrop-blur-sm" />
            <DialogContent class="fixed left-1/2 top-1/2 z-[10001] max-h-[90dvh] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 space-y-4 overflow-y-auto rounded-3xl bg-card p-6 text-sm leading-relaxed text-card-foreground shadow-xl">
              <div class="flex items-center justify-between gap-3">
                <DialogTitle class="text-xl font-bold">{{ t('groupBuy.rules') }}</DialogTitle>
                <DialogClose class="-mr-2 grid size-11 place-items-center rounded-full hover:bg-secondary" :aria-label="t('common.close')"><X class="size-5" /></DialogClose>
              </div>
              <DialogDescription>{{ t('groupBuy.independent') }}</DialogDescription>
              <p v-if="!joinOnly">{{ t('groupBuy.openGuide') }}</p>
              <p>{{ t(privateOnly ? 'groupBuy.friendOnly' : 'groupBuy.joinGuide') }}</p>
              <template v-if="offer">
                <p v-if="!joinOnly">{{ t('groupBuy.inviteTime', { hours: offer.invite_hours }) }}</p>
                <GroupRules :offer="offer" />
              </template>
              <p v-else>{{ t('groupBuy.settleGuide') }}</p>
              <p class="text-muted-foreground">{{ t('groupBuy.cutoff') }}</p>
            </DialogContent>
          </DialogPortal>
        </DialogRoot>
      </div>
    </div>

    <div v-if="privateOnly" aria-hidden="true" class="ticket absolute right-[8%] hidden w-[27%] rotate-6 rounded-[22px] px-4 py-6 text-center text-emerald-950 md:block">
      <Sparkles class="mx-auto mb-1 size-6" />
      <div class="text-sm font-bold">{{ t('groupBuy.leaderUpTo') }}</div>
      <div class="my-2 break-words text-[clamp(1.6rem,4vw,3.5rem)] font-black tracking-tighter">¥{{ leader }}</div>
      <div class="border-t border-dashed border-emerald-900/40 pt-3 text-sm font-bold">{{ t('groupBuy.friends') }}</div>
    </div>
    <img :src="illustration" alt="" class="pointer-events-none absolute -right-2 top-1 w-[35%] max-w-40 md:right-0 md:top-1/2 md:w-[42%] md:max-w-none md:-translate-y-1/2" :class="{ 'md:hidden': privateOnly }" />
  </header>
</template>

<style scoped>
.hero {
  background: radial-gradient(ellipse 52% 145% at 78% 110%, #9880ff 0%, transparent 72%),
    linear-gradient(116deg, #2d1c91 0%, #5135dc 50%, #7351ff 100%);
}
.hero.mint {
  background: radial-gradient(ellipse 48% 135% at 83% 100%, #278879 0%, transparent 75%),
    linear-gradient(120deg, #073934 0%, #085950 68%, #0c7566 100%);
}
.ticket {
  background: linear-gradient(150deg, #f4ffc9, #c4f880);
  box-shadow: 0 20px 38px #002c263d, 0 4px 0 #a6d35d;
}
</style>
