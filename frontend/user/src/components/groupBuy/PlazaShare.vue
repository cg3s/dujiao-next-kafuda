<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Download, Link2, Share, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'
import { useLocalized } from '@/composables/useProduct'
import { useAppStore } from '@/stores/app'
import { copyText } from '@/utils/clipboard'
import { joinRuleKey, rewardTiers, type Offer } from '@/utils/groupBuy'
import { plazaLink } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ offer?: Offer; productName?: string; variant?: 'hero' | 'inline' }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const open = ref(false)
const copying = ref<'idle' | 'copied' | 'manual'>('idle')
const image = ref('')
const failed = ref(false)
const retry = ref(0)
const label = computed(() => t(props.offer ? 'plazaShare.campaign' : 'plazaShare.plaza'))
const link = computed(() => {
  if (isMemberView() || app.isResellerTenant) return ''
  return plazaLink(props.offer ? props.offer.campaign_id || 0 : undefined)
})
const poster = computed(() => {
  if (!open.value || !link.value) return
  const offer = props.offer
  const title = getLocalizedText(offer?.names) || offer?.name || props.productName || t('groupBuy.plaza')
  const lines = [t('plazaShare.tagline')]
  if (offer) {
    const subtitle = getLocalizedText(offer.poster) || props.productName
    if (subtitle && !title.includes(subtitle)) lines.unshift(subtitle)
    lines.push(...rewardTiers(offer).map(tier => t('groupBuy.posterReward', {
      size: tier.size, leader: tier.leader_reward, member: tier.member_reward,
    })))
    lines.push(t(joinRuleKey(offer)), t('groupBuy.inviteTime', { hours: offer.invite_hours }))
  } else {
    lines.push(t('plazaShare.discover'))
  }
  return {
    url: link.value, title, lines,
    caption: t(offer ? 'plazaShare.scanCampaign' : 'plazaShare.scanPlaza'),
    style: {
      brand: String(app.config?.brand?.site_name || '').trim() || window.location.host,
      inviteOnly: offer?.allow_public === false,
    },
  }
})

watch([poster, retry], async ([data], _, cleanup) => {
  image.value = ''
  failed.value = false
  copying.value = 'idle'
  if (!data) return
  let current = true
  cleanup(() => { current = false })
  try {
    const { groupPoster } = await import('@/utils/groupPoster')
    if (!current) return
    const png = await groupPoster(data.url, data.title, data.lines, data.caption, data.style)
    if (current) image.value = png
  } catch {
    if (current) failed.value = true
  }
})

async function copy() {
  const data = poster.value
  if (!data) return
  try {
    await copyText(data.url)
    if (data === poster.value) copying.value = 'copied'
  } catch {
    if (data === poster.value) copying.value = 'manual'
  }
}
</script>

<template>
  <DialogRoot v-if="link" v-model:open="open">
    <DialogTrigger v-bind="$attrs" type="button"
      class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full font-semibold hover:opacity-90"
      :class="variant === 'hero' ? 'bg-white px-5 text-sm text-indigo-800' : 'text-[13px] hover:underline'">
      <Share aria-hidden="true" class="size-4" />{{ label }}
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10000] bg-black/50 backdrop-blur-sm" />
      <DialogContent class="fixed left-1/2 top-1/2 z-[10001] max-h-[92dvh] w-[calc(100%-1.5rem)] max-w-[424px] -translate-x-1/2 -translate-y-1/2 overflow-y-auto overscroll-contain rounded-3xl bg-card px-4 pt-2 pb-5 text-card-foreground shadow-xl sm:px-6 sm:pt-3 sm:pb-6">
        <div class="mb-2 flex items-center justify-between gap-2">
          <DialogTitle class="text-lg font-bold">{{ label }}</DialogTitle>
          <DialogClose class="-mr-2 grid size-11 place-items-center rounded-full hover:bg-secondary" :aria-label="t('common.close')">
            <X class="size-5" aria-hidden="true" />
          </DialogClose>
        </div>
        <img v-if="image" :src="image" :alt="t('plazaShare.alt', { name: poster?.title })"
          class="mx-auto max-h-[49dvh] max-w-full rounded-2xl object-contain" />
        <div v-else-if="failed" role="alert" class="rounded-2xl bg-secondary p-4 text-center text-sm">
          <p>{{ t('plazaShare.failed') }}</p>
          <button type="button" class="min-h-11 font-medium underline" @click="retry++">{{ t('errorBoundary.retry') }}</button>
        </div>
        <div v-else role="status" class="grid h-48 place-items-center rounded-2xl bg-secondary text-sm motion-safe:animate-pulse">
          {{ t('common.loading') }}
        </div>
        <DialogDescription class="mt-3 text-[13px] leading-relaxed text-muted-foreground">
          {{ t('plazaShare.hint') }}
        </DialogDescription>
        <div v-if="copying === 'manual'" class="mt-3">
          <p role="status" class="mb-1 text-xs">{{ t('plazaShare.manual') }}</p>
          <input readonly :value="link" :aria-label="t('plazaShare.copy')" class="min-h-11 w-full rounded-xl border bg-background p-2 text-sm"
            @focus="($event.target as HTMLInputElement).select()" @click="($event.target as HTMLInputElement).select()" />
        </div>
        <div class="mt-4 flex flex-wrap gap-2 text-sm font-semibold">
          <button type="button" class="inline-flex min-h-11 grow items-center justify-center gap-2 rounded-full bg-indigo-600 px-3 text-white hover:bg-indigo-700" aria-live="polite" @click="copy">
            <Check v-if="copying === 'copied'" class="size-4" aria-hidden="true" />
            <Link2 v-else class="size-4" aria-hidden="true" />
            {{ t(copying === 'copied' ? 'groupBuy.copied' : 'plazaShare.copy') }}
          </button>
          <a v-if="image" :href="image" :download="offer ? 'campaign-' + offer.campaign_id + '.png' : 'group-buy.png'"
            class="inline-flex min-h-11 grow items-center justify-center gap-2 rounded-full border px-3 hover:bg-secondary">
            <Download class="size-4" aria-hidden="true" />{{ t('plazaShare.save') }}
          </a>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
