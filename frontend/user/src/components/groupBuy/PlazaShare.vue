<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PromotionPosterDialog from '@/components/PromotionPosterDialog.vue'
import { useLocalized } from '@/composables/useProduct'
import { useAppStore } from '@/stores/app'
import { joinRuleKey, rewardTiers, type Offer } from '@/utils/groupBuy'
import { plazaLink } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ offer?: Offer; campaignId?: number; productName?: string; variant?: 'hero' | 'inline' }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const campaign = computed(() => props.offer ? props.offer.campaign_id || 0 : props.campaignId)
const link = computed(() => {
  if (isMemberView() || app.isResellerTenant) return ''
  return plazaLink(campaign.value)
})
const title = computed(() => getLocalizedText(props.offer?.names) || props.offer?.name || props.productName || t('groupBuy.plaza'))
const generate = computed(() => {
  const offer = props.offer
  const url = link.value
  const name = title.value
  const lines = [t('plazaShare.tagline')]
  if (offer) {
    const subtitle = getLocalizedText(offer.poster) || props.productName
    if (subtitle && !name.includes(subtitle)) lines.unshift(subtitle)
    lines.push(...rewardTiers(offer).map(tier => t('groupBuy.posterReward', {
      size: tier.size, leader: tier.leader_reward, member: tier.member_reward,
    })))
    lines.push(t(joinRuleKey(offer)), t('groupBuy.inviteTime', { hours: offer.invite_hours }))
  } else {
    lines.push(t(campaign.value ? 'groupBuy.joinGuide' : 'plazaShare.discover'))
  }
  const caption = t(campaign.value ? 'plazaShare.scanCampaign' : 'plazaShare.scanPlaza')
  const style = {
    brand: String(app.config?.brand?.site_name || '').trim() || window.location.host,
    inviteOnly: offer?.allow_public === false,
  }
  return async () => {
    const { groupPoster } = await import('@/utils/groupPoster')
    return groupPoster(url, name, lines, caption, style)
  }
})
</script>

<template>
  <PromotionPosterDialog v-if="link" v-bind="$attrs" :url="link" :title="title" :generate="generate"
    :label="t(campaign ? 'plazaShare.campaign' : 'plazaShare.plaza')" :hint="t('plazaShare.hint')"
    :filename="campaign ? 'campaign-' + campaign + '.png' : 'group-buy.png'"
    class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full font-semibold hover:opacity-90"
    :class="variant === 'hero' ? 'bg-white px-5 text-sm text-emerald-900' : 'text-[13px] hover:underline'" />
</template>
