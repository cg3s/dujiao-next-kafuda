<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, RotateCcw, Save } from 'lucide-vue-next'
import { adminAPI, type AffiliateRebateBarSetting } from '@/api/admin'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { notifyError, notifySuccess } from '@/utils/notify'
import AffiliateRebateBarPreview from './components/AffiliateRebateBarPreview.vue'

const { t } = useI18n()
const auth = useAdminAuthStore()
const canEdit = computed(() => auth.hasPermission('PUT:/admin/settings/affiliate/rebate-bar'))
const label = (key: string) => t('admin.rebateBar.' + key)
const defaults: AffiliateRebateBarSetting = {
  enabled: false, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500,
  color: 'green', radius: 16, show_avatar: true, show_time: true, show_more: true,
}
const positions = [
  { value: 'above', banner: 11, bar: 3, product: 24 },
  { value: 'middle', banner: 3, bar: 16, product: 24 },
  { value: 'below', banner: 3, bar: 30, product: 16 },
] as const
const styles = ['strip', 'cards', 'list'] as const
const effects = ['up', 'left', 'fade', 'none'] as const
const colors = { green: '#089b76', blue: '#4465e7', purple: '#8856d9', gold: '#cc801e' }
const options = ['show_avatar', 'show_time', 'show_more'] as const
const saved = ref<AffiliateRebateBarSetting>()
const form = ref({ ...defaults })
const loading = ref(true)
const saving = ref(false)
const dirty = computed(() => saved.value && (Object.keys(defaults) as (keyof AffiliateRebateBarSetting)[])
  .some(key => saved.value?.[key] !== form.value[key]))

function apply(settings: AffiliateRebateBarSetting) {
  saved.value = settings
  form.value = { ...settings }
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
  saving.value = true
  try {
    const { data } = await adminAPI.updateAffiliateRebateBar({ ...form.value })
    if (!data?.data) throw new Error()
    apply(data.data)
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
  } catch (err) {
    if (!(err as { __notified?: boolean })?.__notified) notifyError(t('admin.settings.alerts.saveFailed'))
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>

<template>
  <div class="@container space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.navItems.affiliateRebateBar') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ label('subtitle') }}</p>
        <p class="mt-1 text-xs text-muted-foreground">{{ label('spotlightHint') }}</p>
      </div>
      <div v-if="saved && canEdit" class="flex flex-wrap items-center gap-2">
        <span v-if="dirty" role="status" class="me-1 text-xs text-amber-700 dark:text-amber-400">{{ label('dirty') }}</span>
        <Button variant="outline" :disabled="saving" @click="form = { ...defaults }">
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
    <div v-else class="grid items-start gap-5 @3xl:grid-cols-[minmax(19rem,34%)_minmax(0,1fr)]">
      <fieldset :disabled="!canEdit || saving" class="min-w-0 rounded-xl border bg-card text-sm shadow-sm">
        <div class="flex min-h-14 items-center justify-between gap-3 border-b px-4 py-3">
          <Label for="rebate-bar-enabled" class="text-base font-semibold">{{ label('enabled') }}</Label>
          <Switch id="rebate-bar-enabled" v-model="form.enabled" :disabled="!canEdit || saving" />
        </div>
        <div class="space-y-5 p-4">
          <div>
            <h2 class="mb-2 font-medium">{{ label('position') }}</h2>
            <div class="choices" role="group" :aria-label="label('position')">
              <button v-for="pos in positions" :key="pos.value" type="button"
                :aria-pressed="form.position === pos.value" @click="form.position = pos.value">
                <svg viewBox="0 0 72 38" aria-hidden="true">
                  <rect x="5" :y="pos.banner" width="62" height="10" rx="2" />
                  <rect x="5" :y="pos.bar" width="62" height="5" rx="2" class="highlight" />
                  <rect x="17" :y="pos.product" width="38" height="10" rx="2" />
                </svg>
                {{ label(pos.value) }}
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
          <div class="space-y-4 border-t pt-4">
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
        </div>
      </fieldset>
      <AffiliateRebateBarPreview :settings="form" />
    </div>
  </div>
</template>

<style scoped>
.choices { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: .5rem; }
.choices button { position: relative; border: 1px solid hsl(var(--border)); border-radius: .5rem; color: hsl(var(--muted-foreground)); font-size: .75rem; padding: .5rem .25rem; }
.choices button:hover:enabled { background: hsl(var(--muted)); }
.choices svg { margin: 0 auto .375rem; width: 84%; height: 36px; fill: hsl(var(--muted-foreground) / .25); }
.choices .highlight { fill: #4465e7; }
.choices button[aria-pressed=true] { font-weight: 600; border-color: #4465e7; background: #4465e712; color: #3454cf; }
:global(.dark) .choices button[aria-pressed=true] { color: #9db1ff; }
.choices button[aria-pressed=true]::after { content: '✓'; position: absolute; top: -1px; right: -1px; font-size: .625rem; line-height: 15px; width: 16px; border-radius: 0 .5rem; background: #4465e7; color: white; }
.range { display: grid; grid-template-columns: 1fr 40% 3.5rem; align-items: center; gap: .5rem; }
.range input { min-width: 0; width: 100%; accent-color: hsl(var(--primary)); }
.range output { background: hsl(var(--muted) / .4); border: 1px solid hsl(var(--border)); border-radius: 6px; text-align: center; font-size: .75rem; line-height: 1.75rem; }
</style>
