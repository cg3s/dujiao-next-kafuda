<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Gift, LayoutPanelTop, PanelLeft, RotateCcw, Rows3, Save, Wallet } from 'lucide-vue-next'
import { adminAPI, type AffiliateRebateBarSetting, type AffiliateRebateDisplay, type AffiliateRebateCopy } from '@/api/admin'
import { useAdminAuthStore } from '@/stores/auth'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getImageUrl, isRebateInviteImage } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import AffiliateRebateBarPreview from './components/AffiliateRebateBarPreview.vue'

const { t, locale } = useI18n()
const auth = useAdminAuthStore()
const canEdit = computed(() => auth.hasPermission('PUT:/admin/settings/affiliate/rebate-bar'))
const canPickImage = computed(() => canEdit.value && auth.hasPermission('GET:/admin/media'))
const label = (key: string) => t('admin.rebateBar.' + key)
const languages = { 'zh-CN': 'zhCN', 'zh-TW': 'zhTW', 'en-US': 'enUS' } as const
const editLanguage = ref<keyof typeof languages>(locale.value === 'zh-TW' || locale.value === 'en-US' ? locale.value : 'zh-CN')
const section = ref<'display' | 'copy' | 'invite'>('display')
const modes = [
  { id: 'stage', icon: LayoutPanelTop },
  { id: 'side', icon: PanelLeft },
  { id: 'inline', icon: Rows3 },
] as const
const imagePicker = ref<InstanceType<typeof MediaPicker>>()
const emptyCopy = (): AffiliateRebateCopy => ({
  title: '', earned: '', anonymous: '', invite: '', share: '', how: '', guide: '', description: '', go: '',
})

const DEFAULT_MAX_ITEMS = 10
const MIN_MAX_ITEMS = 1
const MAX_MAX_ITEMS = 100
const maxItemPresets = [5, 10, 20, 50] as const

const normalizeMaxItems = (raw: unknown): number => {
  const num = Math.round(Number(raw))
  if (!Number.isFinite(num) || num <= 0) return DEFAULT_MAX_ITEMS
  return Math.min(MAX_MAX_ITEMS, Math.max(MIN_MAX_ITEMS, num))
}

function makeDisplay(data?: AffiliateRebateDisplay, isHome = false): AffiliateRebateDisplay {
  const spot = data?.spotlight
  const localized = (lang: keyof typeof languages) => ({ ...emptyCopy(), ...spot?.copy?.[lang] })
  return {
    enabled: false, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500,
    color: 'green', radius: 16, show_avatar: true, show_time: true, show_more: true,
    ...data,
    max_items: normalizeMaxItems(data?.max_items),
    spotlight: {
      rotate: data?.effect !== 'none', interval_ms: 10000, page_size: 3,
      invite_enabled: true, invite_image: '', invite_path: '/me/affiliate',
      ...spot,
      mode: !isHome && spot?.mode === 'activity' ? 'stage' : spot?.mode ?? 'stage',
      copy: { 'zh-CN': localized('zh-CN'), 'zh-TW': localized('zh-TW'), 'en-US': localized('en-US') },
    },
  }
}
const routePaths: Record<string, string> = {
  'home': '/',
  'promotions': '/promotions',
  'products': '/products',
  'category-products': '/categories/:slug',
  'product-detail': '/products/:slug',
  'cart': '/cart',
  'checkout': '/checkout',
  'payment': '/pay',
  'virtual-cards': '/vcards',
  'lottery': '/lottery',
  'sms-verify': '/sms',
  'personal-center': '/me',
  'personal-center-orders': '/me/orders',
  'order-detail': '/orders/:order_no',
  'guest-orders': '/guest/orders',
  'guest-order-detail': '/guest/orders/:order_no',
  'personal-center-tickets': '/me/tickets',
  'personal-center-wallet': '/me/wallet',
  'recharge-order-detail': '/recharge-orders/:recharge_no',
  'personal-center-gift-cards': '/me/gift-cards',
  'personal-center-affiliate': '/me/affiliate',
  'personal-center-reseller': '/me/reseller',
  'personal-center-enterprise': '/me/enterprise',
  'personal-center-profile': '/me/profile',
  'personal-center-security': '/me/security',
  'personal-center-api': '/me/api',
  'blog': '/blog',
  'blog-detail': '/blog/:slug',
  'notice': '/notice',
  'tutorial-detail': '/tutorials/:slug',
  'invoice': '/invoice',
  'about': '/about',
  'terms': '/terms',
  'privacy': '/privacy',
  'user-login': '/auth/login',
  'user-register': '/auth/register',
  'user-forgot': '/auth/forgot',
}
const routeLabel = (name: string) => label('routes.' + name)
const selected = ref('home')
const adding = ref('')
function makeForm(data?: AffiliateRebateBarSetting) {
  const routes: Record<string, AffiliateRebateDisplay> = {}
  for (const [name, display] of Object.entries(data?.pages?.routes ?? {})) {
    routes[name] = makeDisplay(display)
  }
  return {
    ...makeDisplay(data, true),
    pages: { home_enabled: data?.pages?.home_enabled ?? true, routes },
  }
}
const settings = ref(makeForm())
const routes = computed(() => settings.value.pages.routes)
const home = computed(() => selected.value === 'home')
const pageModes = computed(() => home.value ? [...modes, { id: 'activity', icon: Wallet } as const] : modes)
const form = computed(() => routes.value[selected.value] ?? settings.value)
const pageEnabled = computed({
  get: () => home.value ? settings.value.pages.home_enabled : form.value.enabled,
  set: (value: boolean) => {
    if (home.value) settings.value.pages.home_enabled = value
    else form.value.enabled = value
  },
})
const preview = computed(() => ({ ...form.value, enabled: settings.value.enabled && pageEnabled.value }))
const available = computed(() => Object.keys(routePaths).filter(name => name !== 'home' && !routes.value[name]))
function selectPage(name: string) {
  selected.value = name
  section.value = 'display'
}
function addPage() {
  if (!canEdit.value || saving.value || !available.value.includes(adding.value)) return
  const { pages, ...base } = settings.value
  const page = makeDisplay(base)
  page.enabled = true
  if (page.position === 'middle') page.position = 'above'
  pages.routes[adding.value] = page
  selectPage(adding.value)
  adding.value = ''
}
function removePage() {
  if (!canEdit.value || saving.value || home.value) return
  delete routes.value[selected.value]
  selectPage('home')
}
const positions = [
  { value: 'above', header: 11, bar: 3, product: 24 },
  { value: 'middle', header: 3, bar: 16, product: 24 },
  { value: 'below', header: 3, bar: 30, product: 16 },
] as const
const styles = ['strip', 'cards', 'list'] as const
const effects = ['up', 'left', 'fade', 'none'] as const
const colors = { green: '#089b76', blue: '#4465e7', purple: '#8856d9', gold: '#cc801e' }
const options = ['show_avatar', 'show_time', 'show_more'] as const
const saved = ref<string>()
const pagePositions = computed(() => home.value ? positions : positions.filter(pos => pos.value !== 'middle'))
const spot = computed(() => form.value.spotlight)
const inline = computed(() => spot.value.mode === 'inline')
const copy = computed(() => spot.value.copy[editLanguage.value])
const copyFields = computed<(keyof AffiliateRebateCopy)[]>(() => {
  if (section.value === 'invite') return ['invite', 'share', 'how', 'guide', 'description', 'go']
  if (inline.value) return ['title', 'earned']
  return spot.value.mode === 'side' ? ['title', 'anonymous'] : ['title', 'earned', 'anonymous']
})
const placeholder = (key: keyof AffiliateRebateCopy) =>
  t('admin.rebateBar.' + (key === 'title' && spot.value.mode === 'activity' && spot.value.invite_enabled
    ? 'activityTitle' : 'defaults.' + key), {}, { locale: editLanguage.value })
const loading = ref(true)
const saving = ref(false)
const dirty = computed(() => saved.value !== undefined && saved.value !== JSON.stringify(settings.value))
const invalidPath = computed(() => isInvalidPath(spot.value.invite_path))
function isInvalidPath(path: string) {
  if (!path.startsWith('/') || /\s/.test(path)) return true
  try {
    const decoded = decodeURIComponent(path)
    return /\/\/|[\\%\p{Cc}]/u.test(decoded) || decoded.split(/[/?#&=]/).some(s => s === '.' || s === '..')
  } catch {
    return true
  }
}

function setImage(value: string | string[]) {
  if (!canPickImage.value || saving.value || typeof value !== 'string') return
  if (value && !isRebateInviteImage(value)) {
    notifyError(label('badImage'))
    return
  }
  spot.value.invite_image = value
}

function apply(data: AffiliateRebateBarSetting) {
  settings.value = makeForm(data)
  if (!home.value && !routes.value[selected.value]) selectPage('home')
  saved.value = JSON.stringify(settings.value)
}

function restore() {
  settings.value = makeForm()
  adding.value = ''
  selectPage('home')
}

async function load() {
  loading.value = true
  try {
    const { data } = await adminAPI.getAffiliateRebateBar()
    if (!data?.data) throw new Error()
    apply(data.data)
  } catch {
    saved.value = undefined
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!dirty.value || !canEdit.value || saving.value) return
  const invalid = Object.entries({ home: settings.value, ...routes.value })
    .find(([, display]) => isInvalidPath(display.spotlight.invite_path))
  if (invalid) {
    selected.value = invalid[0]
    section.value = 'invite'
    notifyError(label('badPath'))
    return
  }
  saving.value = true
  try {
    const { data } = await adminAPI.updateAffiliateRebateBar(makeForm(settings.value))
    if (!data?.data) throw new Error()
    apply(data.data)
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
  } catch (err) {
    if (!(err as { __notified?: boolean })?.__notified) notifyError(t('admin.settings.alerts.saveFailed'))
  } finally {
    saving.value = false
  }
}
useAdminQuery({ section: queryValue(section, ['display', 'copy', 'invite']) })

onMounted(load)
</script>

<template>
  <div class="@container space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.navItems.affiliateRebateBar') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ label('subtitle') }}</p>
      </div>
      <div v-if="saved && canEdit" class="flex flex-wrap items-center gap-2">
        <span v-if="dirty" role="status" class="me-1 text-xs text-amber-700 dark:text-amber-400">{{ label('dirty') }}</span>
        <Button variant="outline" :disabled="saving" @click="restore">
          <RotateCcw />{{ label('restore') }}
        </Button>
        <Button :disabled="!dirty || saving" @click="save">
          <Save />{{ saving ? t('admin.common.submitting') : label('save') }}
        </Button>
      </div>
    </div>
    <p v-if="loading" role="status" class="text-sm text-muted-foreground">{{ t('admin.common.loading') }}</p>
    <div v-else-if="!saved" role="alert" class="flex items-center gap-3 text-sm">
      {{ t('admin.settings.alerts.loadFailed') }}
      <Button size="sm" variant="outline" @click="load">{{ t('admin.common.refresh') }}</Button>
    </div>
    <div v-else class="grid items-start gap-5 @3xl:grid-cols-[minmax(21rem,39%)_minmax(0,1fr)]">
      <div class="min-w-0 rounded-xl border bg-card text-sm shadow-sm">
        <div class="flex min-h-14 items-center justify-between gap-3 border-b px-4 py-3">
          <Label for="rebate-bar-enabled" class="text-base font-semibold">{{ label('enabled') }}</Label>
          <Switch id="rebate-bar-enabled" v-model="settings.enabled" :disabled="!canEdit || saving" />
        </div>
        <div class="space-y-3 border-b p-4">
          <Label for="rebate-route">{{ label('pages') }}</Label>
          <div v-if="canEdit && available.length" class="flex items-center gap-2">
            <select id="rebate-route" v-model="adding" :disabled="saving" class="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-sm">
              <option disabled value="">{{ label('choosePage') }}</option>
              <option v-for="name in available" :key="name" :value="name">{{ routeLabel(name) }} · {{ routePaths[name] }}</option>
            </select>
            <Button id="rebate-add" type="button" variant="outline" size="sm" :disabled="!adding || saving" @click="addPage">{{ label('addPage') }}</Button>
          </div>
          <div class="flex flex-wrap gap-1.5" role="group" :aria-label="label('pages')">
            <Button v-for="name in ['home', ...Object.keys(routes)]" :key="name" type="button" size="sm"
              :variant="selected === name ? 'default' : 'outline'" :aria-pressed="selected === name"
              :data-route="name" :title="routePaths[name]" @click="selectPage(name)">
              {{ routeLabel(name) }}
              <span v-if="!(name === 'home' ? settings.pages.home_enabled : routes[name]?.enabled)" class="text-xs">· {{ label('hidden') }}</span>
            </Button>
          </div>
          <p class="text-xs leading-relaxed text-muted-foreground">{{ label('pagesHint') }}</p>
          <div class="flex items-center gap-2 border-t pt-3">
            <Switch id="rebate-page-enabled" v-model="pageEnabled" :disabled="!canEdit || saving" />
            <Label for="rebate-page-enabled">{{ label('pageEnabled') }}</Label>
            <Button v-if="canEdit && !home" id="rebate-remove" type="button" variant="ghost" size="sm" class="ml-auto text-destructive"
              :disabled="saving" @click="removePage">{{ label('removePage') }}</Button>
          </div>
        </div>
        <div class="mx-4 mt-4 flex gap-1 rounded-lg bg-muted p-1">
          <button v-for="tab in (['display', 'copy', 'invite'] as const)" v-show="tab !== 'invite' || !inline || invalidPath" :key="tab"
            type="button" :aria-pressed="section === tab" :data-section="tab"
            class="min-h-8 flex-1 rounded-md px-1 py-1 text-xs font-medium transition-colors"
            :class="section === tab ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
            @click="section = tab">
            {{ label(tab === 'display' ? tab : tab + 'Tab') }}
          </button>
        </div>
        <div v-if="section !== 'display'" class="mx-4 mt-4 space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <Label for="rebate-language">{{ label('language') }}</Label>
            <select id="rebate-language" v-model="editLanguage" class="h-8 rounded-md border border-input bg-background px-2 text-xs">
              <option v-for="(name, code) in languages" :key="code" :value="code">{{ t('admin.common.lang.' + name) }}</option>
            </select>
          </div>
          <p class="text-xs text-muted-foreground">{{ label('fallback') }}</p>
        </div>
        <fieldset :disabled="!canEdit || saving" class="min-w-0 space-y-5 p-4">
          <template v-if="section === 'display'">
            <div class="space-y-2">
              <h2 class="font-medium">{{ label('mode') }}</h2>
              <div class="choices" :class="{ pair: home }" role="group" :aria-label="label('mode')">
                <button v-for="mode in pageModes" :key="mode.id" type="button" :data-mode="mode.id"
                  :aria-pressed="spot.mode === mode.id" @click="spot.mode = mode.id">
                  <component :is="mode.icon" aria-hidden="true" class="mode-icon" />
                  {{ label(!home && mode.id === 'stage' ? 'summary' : mode.id) }}
                </button>
              </div>
              <p class="text-xs leading-relaxed text-muted-foreground">{{ label(!home && spot.mode === 'stage' ? 'summaryHint' : spot.mode + 'Hint') }}</p>
            </div>
            <template v-if="inline">
              <div>
                <h2 class="mb-2 font-medium">{{ label('position') }}</h2>
                <div class="choices" :class="{ pair: !home }" role="group" :aria-label="label('position')">
                  <button v-for="pos in pagePositions" :key="pos.value" type="button"
                    :aria-pressed="form.position === pos.value" @click="form.position = pos.value">
                    <svg viewBox="0 0 72 38" aria-hidden="true">
                      <rect x="5" :y="pos.header" width="62" height="10" rx="2" />
                      <rect x="5" :y="pos.bar" width="62" height="5" rx="2" class="highlight" />
                      <rect x="17" :y="pos.product" width="38" height="10" rx="2" />
                    </svg>
                    {{ label(home ? pos.value : pos.value === 'above' ? 'pageTop' : 'pageBottom') }}
                  </button>
                </div>
              </div>
              <div>
                <h2 class="mb-2 font-medium">{{ label('style') }}</h2>
                <div class="choices" role="group" :aria-label="label('style')">
                  <button v-for="style in styles" :key="style" type="button" :aria-pressed="form.style === style" @click="form.style = style">
                    <svg viewBox="0 0 72 38" aria-hidden="true">
                      <g v-if="style === 'cards'">
                        <g v-for="x in [3, 38]" :key="x">
                          <rect :x="x" y="4" width="31" height="30" rx="4" class="fill-muted" />
                          <circle :cx="x+8" cy="13" r="4" class="highlight" />
                          <rect :x="x+15" y="11" width="11" height="4" rx="2" />
                          <rect :x="x+5" y="23" width="20" height="4" rx="2" class="highlight" />
                        </g>
                      </g>
                      <g v-else>
                        <rect v-if="style === 'strip'" x="3" y="8" width="66" height="22" rx="5" class="fill-muted" />
                        <g v-for="y in style === 'list' ? [7, 19, 31] : [19]" :key="y">
                          <circle cx="10" :cy="y" r="3.5" class="highlight" />
                          <rect x="18" :y="y-2" width="27" height="4" rx="2" />
                          <rect x="50" :y="y-2" width="15" height="4" rx="2" class="highlight" />
                        </g>
                      </g>
                    </svg>
                    {{ label(style) }}
                  </button>
                </div>
              </div>
              <div class="space-y-4 border-t pt-4">
                <div class="flex items-center justify-between gap-2">
                  <Label for="rebate-bar-effect">{{ label('effect') }}</Label>
                  <Select v-model="form.effect" :disabled="!canEdit || saving">
                    <SelectTrigger id="rebate-bar-effect" class="h-8 w-36"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="effect in effects" :key="effect" :value="effect">{{ label(effect) }}</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <label v-if="form.effect !== 'none'" class="range">
                  {{ label('interval') }}
                  <input v-model.number="form.interval_ms" type="range" min="3000" max="12000" step="500" :aria-label="label('interval')" />
                  <output>{{ t('admin.rebateBar.seconds', { n: form.interval_ms / 1000 }) }}</output>
                </label>
              </div>
            </template>
            <div v-else class="space-y-4 border-t pt-4">
              <template v-if="spot.mode === 'stage' || spot.mode === 'activity'">
                <div class="flex items-center justify-between gap-3">
                  <div>
                    <Label for="rebate-rotate">{{ label('rotate') }}</Label>
                    <p class="mt-1 text-xs text-muted-foreground">{{ label('rotateHint') }}</p>
                  </div>
                  <Switch id="rebate-rotate" v-model="spot.rotate" :disabled="!canEdit || saving" />
                </div>
                <label v-if="spot.rotate" class="range">
                  {{ label('interval') }}
                  <input v-model.number="spot.interval_ms" type="range" min="3000" max="30000" step="500" :aria-label="label('interval')" />
                  <output>{{ t('admin.rebateBar.seconds', { n: spot.interval_ms / 1000 }) }}</output>
                </label>
              </template>
              <div class="flex items-center justify-between gap-2">
                <Label for="rebate-page-size">{{ label('pageSize') }}</Label>
                <select id="rebate-page-size" v-model.number="spot.page_size" class="h-8 rounded-md border border-input bg-background px-2">
                  <option v-for="n in [1, 2, 3, 4, 6, 12]" :key="n" :value="n">{{ t('admin.rebateBar.rows', { n }) }}</option>
                </select>
              </div>
              <p v-if="!form.show_more" class="text-xs text-muted-foreground">{{ label('pageLimit') }}</p>
            </div>
            <div class="space-y-4 border-t pt-4">
              <div class="space-y-2">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <Label for="rebate-max-items">{{ label('maxItems') }}</Label>
                  <div class="flex items-center gap-1.5">
                    <button
                      v-for="preset in maxItemPresets"
                      :key="preset"
                      type="button"
                      :data-max-items-preset="preset"
                      class="rounded border px-1.5 py-0.5 font-mono text-[11px] leading-none transition-colors"
                      :class="form.max_items === preset
                        ? 'border-primary bg-primary text-primary-foreground font-semibold'
                        : 'border-border bg-background text-muted-foreground hover:border-primary/50 hover:text-foreground'"
                      @click="form.max_items = preset"
                    >
                      {{ preset }}
                    </button>
                    <Input
                      id="rebate-max-items"
                      v-model.number="form.max_items"
                      type="number"
                      :min="MIN_MAX_ITEMS"
                      :max="MAX_MAX_ITEMS"
                      step="1"
                      class="h-8 w-20 text-right font-mono tabular-nums"
                    />
                  </div>
                </div>
                <p class="text-xs text-muted-foreground">{{ label('maxItemsHint') }}</p>
              </div>
              <p v-if="spot.mode === 'activity'" class="text-xs leading-relaxed text-muted-foreground">{{ label('activityDetails') }}</p>
              <div class="flex items-center justify-between gap-2">
                <span>{{ label('color') }}</span>
                <div role="group" class="flex gap-1" :aria-label="label('color')">
                  <button v-for="(hex, key) in colors" :key="key" type="button" :aria-pressed="form.color === key"
                    :aria-label="label(key)" :title="label(key)" class="grid size-8 place-items-center" @click="form.color = key">
                    <span class="grid size-5 place-items-center rounded-full" :class="{ 'outline-2 outline-offset-2': form.color === key }"
                      :style="{ backgroundColor: hex, outlineColor: hex }">
                      <Check v-if="form.color === key" class="size-3.5 text-white" :stroke-width="3" />
                    </span>
                  </button>
                </div>
              </div>
              <label class="range">
                {{ label('radius') }}
                <input v-model.number="form.radius" type="range" min="0" max="24" step="1" :aria-label="label('radius')" />
                <output>{{ t('admin.rebateBar.pixels', { n: form.radius }) }}</output>
              </label>
              <div class="flex flex-wrap justify-between gap-2">
                <Label v-for="key in options" :key="key" class="flex items-center gap-1.5 text-xs">
                  <Checkbox v-model="form[key]" :disabled="!canEdit || saving" />{{ label(key) }}
                </Label>
              </div>
            </div>
          </template>
          <template v-else>
            <div v-if="section === 'invite'" class="flex items-center justify-between gap-3">
              <div>
                <Label for="rebate-invite-enabled">{{ label('inviteEnabled') }}</Label>
                <p class="mt-1 text-xs text-muted-foreground">{{ label('inviteHint') }}</p>
              </div>
              <Switch id="rebate-invite-enabled" v-model="spot.invite_enabled" :disabled="!canEdit || saving" />
            </div>
            <div v-if="section === 'invite'" class="flex flex-wrap items-center gap-2">
              <div class="grid size-12 shrink-0 place-items-center rounded-lg border bg-muted/40">
                <img v-if="isRebateInviteImage(spot.invite_image)" :src="getImageUrl(spot.invite_image)" class="size-10 object-contain" :alt="label('inviteImage')" />
                <Gift v-else class="size-5 text-muted-foreground" aria-hidden="true" />
              </div>
              <Button v-if="canPickImage" type="button" variant="outline" size="sm" @click="imagePicker?.openPicker()">{{ label('pickImage') }}</Button>
              <Button v-if="canEdit && spot.invite_image" type="button" variant="ghost" size="sm" @click="spot.invite_image = ''">{{ label('clearImage') }}</Button>
              <MediaPicker v-if="canPickImage" ref="imagePicker" :model-value="spot.invite_image" dialog-only scene="common" @update:model-value="setImage" />
            </div>
            <div v-for="key in copyFields" :key="editLanguage + key" class="space-y-1.5">
              <Label :for="'rebate-text-' + key">{{ label('fields.' + key) }}</Label>
              <Textarea v-if="key === 'description'" :id="'rebate-text-' + key" v-model="copy[key]" :placeholder="placeholder(key)" maxlength="500" rows="4" />
              <Input v-else :id="'rebate-text-' + key" v-model="copy[key]" :placeholder="placeholder(key)" maxlength="80" />
            </div>
            <div v-if="section === 'invite'" class="space-y-1.5 border-t pt-4">
              <Label for="rebate-invite-path">{{ label('invitePath') }}</Label>
              <Input id="rebate-invite-path" v-model="spot.invite_path" placeholder="/me/affiliate"
                :aria-invalid="invalidPath" aria-describedby="rebate-path-help" />
              <p id="rebate-path-help" :class="invalidPath ? 'text-destructive' : 'text-muted-foreground'" class="text-xs">
                {{ label(invalidPath ? 'badPath' : 'pathHint') }}
              </p>
            </div>
          </template>
        </fieldset>
      </div>
      <AffiliateRebateBarPreview :key="selected" class="@3xl:sticky @3xl:top-4" :settings="preview" :language="editLanguage" :section="section" :page-label="routeLabel(selected)" />
    </div>
  </div>
</template>

<style scoped>
.choices { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: .5rem; }
.choices.pair { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.choices button { position: relative; border: 1px solid hsl(var(--border)); border-radius: .5rem; color: hsl(var(--muted-foreground)); font-size: .75rem; padding: .5rem .25rem; }
.choices button:hover:enabled { background: hsl(var(--muted)); }
.choices svg { margin: 0 auto .375rem; width: 84%; height: 36px; fill: hsl(var(--muted-foreground) / .25); }
.choices .mode-icon { width: 24px; height: 24px; margin-top: 4px; fill: none; stroke-width: 1.6; }
.choices .highlight { fill: #4465e7; }
.choices button[aria-pressed=true] { font-weight: 600; border-color: #4465e7; background: #4465e712; color: #3454cf; }
:global(.dark) .choices button[aria-pressed=true] { color: #9db1ff; }
.choices button[aria-pressed=true]::after { content: '✓'; position: absolute; top: -1px; right: -1px; font-size: .625rem; line-height: 15px; width: 16px; border-radius: 0 .5rem; background: #4465e7; color: white; }
.range { display: grid; grid-template-columns: 1fr 40% 3.5rem; align-items: center; gap: .5rem; }
.range input { min-width: 0; width: 100%; accent-color: hsl(var(--primary)); }
.range output { background: hsl(var(--muted) / .4); border: 1px solid hsl(var(--border)); border-radius: 6px; text-align: center; font-size: .75rem; line-height: 1.75rem; }
</style>
