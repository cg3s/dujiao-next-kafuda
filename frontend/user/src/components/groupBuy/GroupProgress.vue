<template>
  <article class="space-y-4 rounded-[22px] border bg-card p-4 text-sm text-foreground sm:p-6">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <GroupFaces :size="group.size" :count="group.count" />
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="font-semibold"><span v-if="inOrder">{{ t('groupBuy.tracking') }} · </span>{{ title }}</h3>
            <GroupOrderBadge v-if="inOrder && group.role" :role="group.role" />
          </div>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {{ t('groupBuy.' + group.role) }} · {{ t('groupBuy.progress', { count: group.count, size: group.size }) }}
          </p>
          <p v-if="group.paid_count != null && group.delivered_count != null" class="mt-1 text-xs text-muted-foreground">
            {{ t('groupBuy.verifiedProgress', { paid: group.paid_count, delivered: group.delivered_count }) }}
          </p>
          <p v-if="group.previous_rules" class="mt-1 text-xs text-muted-foreground">{{ t('groupBuy.previousRules') }}</p>
        </div>
      </div>
      <button type="button" class="inline-flex min-h-11 items-center gap-2 rounded-full bg-secondary px-4 font-medium"
        :disabled="busy" @click="refresh()">
        {{ t('groupBuy.status.' + group.status) }}
        <RefreshCw :aria-label="t('groupBuy.refresh')" class="size-3.5" :class="{ 'motion-safe:animate-spin': busy }" />
      </button>
    </header>

    <div class="flex flex-wrap justify-between gap-3 rounded-2xl bg-emerald-500/7 p-4">
      <div>
        <p class="text-xs text-muted-foreground">{{ t(['rewarded', 'review_closed'].includes(group.status) ? 'groupBuy.credited' : 'groupBuy.reward') }}</p>
        <strong class="text-xl tabular-nums text-emerald-700 dark:text-emerald-300">¥{{ reward }}</strong>
      </div>
      <div v-if="group.status === 'open'">
        <p class="text-xs text-muted-foreground">{{ t('groupBuy.ends', { date: deadline(group.expires_at) }) }}</p>
        <strong class="text-lg tabular-nums">{{ countdown(group.expires_at) }}</strong>
      </div>
      <span v-else-if="group.status === 'confirming' && group.confirm_at">{{ t('groupBuy.confirmAt', { date: deadline(group.confirm_at) }) }}</span>
    </div>

    <p v-if="group.status === 'payment_verifying'" class="font-semibold text-amber-700 dark:text-amber-300">{{ t('groupBuy.verifying') }}</p>
    <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
    <div v-if="shareUrl" class="space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="inline-flex min-h-11 items-center gap-2 rounded-full bg-emerald-600 px-5 font-semibold text-white hover:bg-emerald-700" @click="copy">
          <Link2 class="size-4" />{{ t(copied ? 'groupBuy.copied' : 'groupBuy.copy') }}
        </button>
        <button type="button" class="inline-flex min-h-11 items-center gap-2 rounded-full border px-4 font-semibold" :disabled="busy" @click="makePoster">
          <QrCode class="size-4" />{{ t('groupBuy.poster') }}
        </button>
      </div>
      <input v-if="manual" readonly :value="shareUrl" :aria-label="t('groupBuy.copy')" class="min-h-11 w-full rounded-xl border bg-background p-2" @focus="($event.target as HTMLInputElement).select()" @copy="trackShare('copy')" />
      <a v-if="poster" :href="poster" download="ai-buddy.png" class="block max-w-64 text-center font-semibold">
        <img :src="poster" :alt="t('groupBuy.poster')" class="mb-2 w-full rounded-2xl" />
        {{ t('groupBuy.savePoster') }}
      </a>
      <label v-if="group.offer.allow_public || group.public" class="flex min-h-11 cursor-pointer items-center gap-2">
        <input type="checkbox" class="size-4 accent-emerald-600" :checked="group.public" :disabled="busy" @change="toggleVisibility" />
        {{ t('groupBuy.public') }}
      </label>
    </div>

    <div class="flex flex-wrap items-center gap-x-5">
      <RouterLink v-if="group.role === 'member' && !group.order_no && joinable" class="inline-flex min-h-11 items-center rounded-full bg-emerald-600 px-5 font-semibold text-white hover:bg-emerald-700"
        :to="{ path: teamPath, query: { resume: group.id } }">{{ t('groupBuy.resume') }}</RouterLink>
      <RouterLink v-if="group.order_no && !inOrder" class="inline-flex min-h-11 items-center font-medium hover:underline"
        :to="'/orders/' + encodeURIComponent(group.order_no)">{{ t('groupBuy.originalOrder') }}</RouterLink>
      <RouterLink v-if="group.status === 'rewarded'" to="/me/wallet" class="inline-flex min-h-11 items-center font-medium hover:underline">{{ t('personalCenter.tabs.wallet') }}</RouterLink>
      <RouterLink v-if="group.status === 'review'" to="/me/tickets" class="inline-flex min-h-11 items-center font-medium hover:underline">{{ t('tickets.title') }}</RouterLink>
      <RouterLink v-if="inOrder" to="/me/group-buys" class="inline-flex min-h-11 items-center font-medium hover:underline">{{ t('groupBuy.mine') }}</RouterLink>
      <details class="min-w-0 basis-full text-muted-foreground">
        <summary class="cursor-pointer py-3">{{ t('groupBuy.rules') }} · {{ group.id }}</summary>
        <GroupRules :offer="group.offer" />
      </details>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Link2, QrCode, RefreshCw } from 'lucide-vue-next'
import { groupBuyAPI } from '@/api/groupBuy'
import { useGroupTime } from '@/composables/useGroupTime'
import { useGroupEvents } from '@/composables/useGroupEvents'
import { useLocalized } from '@/composables/useProduct'
import { toast } from '@/composables/useToast'
import { copyText } from '@/utils/clipboard'
import { canJoin, joinRuleKey, type Group } from '@/utils/groupBuy'
import { teamLink, teamPath } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'
import GroupRules from './GroupRules.vue'
import GroupFaces from './GroupFaces.vue'
import GroupOrderBadge from './GroupOrderBadge.vue'

const props = defineProps<{ group: Group; inOrder?: boolean; adminAssist?: boolean }>()
const emit = defineEmits<{ update: [value: Group] }>()
const { t, locale } = useI18n()
const { getLocalizedText } = useLocalized()
const { now, countdown, deadline } = useGroupTime()
const title = computed(() => getLocalizedText(props.group.offer.names) || props.group.offer.name)
const joinable = computed(() => canJoin(props.group, now.value))
const reward = computed(() => ['expired', 'void'].includes(props.group.status) ? '0.00'
  : props.group.reward ?? (props.group.role === 'leader' ? props.group.offer.leader_reward : props.group.offer.member_reward))
const shareUrl = computed(() => props.group.role === 'leader' && joinable.value && props.group.share_token
  ? teamLink(props.group.share_token) : '')
const record = useGroupEvents()
function trackShare(action: 'copy' | 'poster') {
  if (props.adminAssist || isMemberView()) return
  if (props.group.id && shareUrl.value) record({ group_id: props.group.id, action })
}
const copied = ref(false)
const manual = ref(false)
const busy = ref(false)
const error = ref('')
const poster = ref('')
watch([shareUrl, locale], () => { copied.value = false; manual.value = false; poster.value = '' })

async function refresh(changeVisibility = false) {
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (changeVisibility && isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  if (busy.value) return
  busy.value = true
  error.value = ''
  const id = props.group.id
  try {
    if (changeVisibility === true) await groupBuyAPI.visibility(id, !props.group.public)
    const next = await groupBuyAPI.get(id)
    if (props.group.id === id) emit('update', next)
  } catch { error.value = t('groupBuy.failed') }
  finally { busy.value = false }
}

function toggleVisibility(event: Event) {
  const checkbox = event.target as HTMLInputElement
  checkbox.checked = props.group.public
  void refresh(true)
}

async function copy() {
  const url = shareUrl.value
  if (!url) return
  try {
    await copyText(url)
    if (shareUrl.value !== url) return
    copied.value = true
    trackShare('copy')
  } catch { manual.value = true }
}

async function makePoster() {
  if (busy.value || !shareUrl.value) return
  const url = shareUrl.value
  const { offer, expires_at } = props.group
  error.value = ''
  busy.value = true
  try {
    const { groupPoster } = await import('@/utils/groupPoster')
    const tiers = offer.tiers?.length ? offer.tiers : [{ ...offer, size: 2 }]
    const image = await groupPoster(url, title.value, [
      getLocalizedText(offer.poster) || offer.product_slug,
      ...tiers.map(tier => t('groupBuy.posterReward', { size: tier.size, leader: tier.leader_reward, member: tier.member_reward })),
      t(joinRuleKey(offer)),
      t('groupBuy.terms', { hours: offer.confirm_hours }),
      t('groupBuy.ends', { date: deadline(expires_at) }),
    ], t('groupBuy.scan'))
    if (url === shareUrl.value) {
      poster.value = image
      trackShare('poster')
    }
  } catch { error.value = t('groupBuy.failed') }
  finally { busy.value = false }
}
</script>
