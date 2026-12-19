<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Database, RefreshCw, Save } from 'lucide-vue-next'
import type { OrbitCachePolicy, OrbitCatalogCache } from '@/api/orbitcard'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { formatDate } from '@/utils/format'

const props = defineProps<{
  cache?: OrbitCatalogCache
  busy: boolean
  pending: boolean
  editable: boolean
  ready: boolean
  cooling: boolean
}>()
const emit = defineEmits<{ save: [policy: OrbitCachePolicy]; reload: [] }>()
const { t } = useI18n()
const statuses = { empty: 'cacheEmpty', fresh: 'cacheFresh', stale: 'cacheStale', partial: 'cachePartial', failed: 'cacheFailed' }
const modes = { manual: 'cacheManual', before: 'cacheBefore', fixed: 'cacheFixed' } as const
const mode = ref<keyof typeof modes>('manual')
const ttl = ref('')
const interval = ref('')
const failed = computed(() => props.cache?.status === 'failed' || props.cache?.status === 'partial')
const locked = computed(() => !props.ready || props.pending || props.busy || !props.editable)
const times = computed(() => [
  { key: 'cacheSynced', date: props.cache?.synced_at },
  { key: 'cacheAttempt', date: props.cache?.last_attempt_at },
  { key: 'cacheExpires', date: props.cache?.expires_at },
  { key: 'cacheNext', date: props.cache?.next_refresh_at },
])

function restore() {
  if (!props.cache) return
  const seconds = props.cache.refresh_interval_seconds
  ttl.value = String(props.cache.ttl_seconds)
  mode.value = seconds === -1 ? 'manual' : seconds === 0 ? 'before' : 'fixed'
  interval.value = seconds > 0 ? String(seconds) : ''
}
// Ordinary syncs only update snapshot times. Keep policy edits until a new revision is loaded.
watch(() => props.cache?.policy_version, restore, { immediate: true })
const validSeconds = (value: string) => /^\d+$/.test(value) && Number(value) >= 60 && Number(value) <= 86400
const validTtl = computed(() => validSeconds(ttl.value))
const validInterval = computed(() => mode.value !== 'fixed' || validSeconds(interval.value))
const seconds = computed(() => mode.value === 'fixed' ? Number(interval.value) : mode.value === 'manual' ? -1 : 0)
const changed = computed(() => !!props.cache && (!validInterval.value || Number(ttl.value) !== props.cache.ttl_seconds ||
  seconds.value !== props.cache.refresh_interval_seconds))
const canSave = computed(() => changed.value && !locked.value && validTtl.value && validInterval.value)
function save() {
  if (!canSave.value || !props.cache) return
  emit('save', { policy_version: props.cache.policy_version, ttl_seconds: Number(ttl.value), refresh_interval_seconds: seconds.value })
}
</script>

<template>
  <section class="@container min-w-0 space-y-4 rounded-xl border bg-card p-4 sm:p-5" data-catalog-cache>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2.5">
        <h2 class="flex items-center gap-2 text-base font-semibold"><Database class="size-4" />{{ t('orbitcard.cacheTitle') }}</h2>
        <Badge v-if="cache" role="status" variant="secondary"
          :class="cache.refreshing ? 'bg-primary/10 text-primary'
            : failed || cache.status === 'stale' ? 'bg-amber-500/10 text-amber-800 dark:text-amber-300'
            : cache.status === 'fresh' ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400' : ''">
          {{ t(cache.refreshing ? 'orbitcard.syncing' : 'orbitcard.' + statuses[cache.status]) }}
        </Badge>
      </div>
      <Button v-if="ready" type="button" size="sm" variant="ghost" :disabled="busy" :title="t('orbitcard.cacheReload')"
        data-cache-reload @click="emit('reload')">
        <RefreshCw /><span class="@max-[26rem]:sr-only">{{ t('orbitcard.cacheReload') }}</span>
      </Button>
    </div>
    <p v-if="!ready || !cache" class="text-sm text-muted-foreground">
      {{ t(!ready ? 'orbitcard.enableFirst' : 'orbitcard.cacheUnavailable') }}
    </p>
    <template v-else>
      <dl class="grid grid-cols-2 gap-3 rounded-lg bg-muted/45 p-3 text-xs @min-[46rem]:grid-cols-4">
        <div v-for="entry in times" :key="entry.key" class="space-y-1">
          <dt class="text-muted-foreground">{{ t('orbitcard.' + entry.key) }}</dt>
          <dd class="font-medium tabular-nums">
            <time v-if="entry.date" :datetime="entry.date">{{ formatDate(entry.date) }}</time>
            <span v-else-if="entry.key === 'cacheNext' && cache.refresh_interval_seconds === -1">{{ t('orbitcard.cacheManual') }}</span>
            <span v-else>—</span>
          </dd>
        </div>
      </dl>
      <div v-if="failed || cooling" role="status" class="space-y-1 text-xs text-amber-800 dark:text-amber-300">
        <p v-if="failed">{{ t('orbitcard.cacheKept') }}</p>
        <p v-if="cooling">{{ t('orbitcard.cacheRetry', { time: formatDate(cache.retry_at) }) }}</p>
      </div>
      <div class="flex flex-wrap items-end gap-3">
        <div class="min-w-0 grow space-y-1.5 @max-[36rem]:basis-full">
          <div id="oc-refresh-label" class="text-xs font-medium">{{ t('orbitcard.cacheMode') }}</div>
          <div class="flex gap-1 rounded-lg bg-muted/60 p-1" role="group" aria-labelledby="oc-refresh-label">
            <Button v-for="(label, key) in modes" :key="key" type="button" size="sm" variant="ghost"
              class="h-auto min-h-7 min-w-0 flex-1 px-1 py-1 whitespace-normal wrap-anywhere"
              :class="mode === key ? 'bg-card shadow-sm' : 'text-muted-foreground'" :aria-pressed="mode === key"
              :data-cache-mode="key" :disabled="locked" @click="mode = key">{{ t('orbitcard.' + label) }}</Button>
          </div>
        </div>
        <label class="min-w-0 flex-1 basis-28 space-y-1.5 text-xs font-medium">
          <span class="block">{{ t('orbitcard.cacheTtl') }}</span>
          <Input v-model="ttl" data-cache-ttl inputmode="numeric" :aria-invalid="!validTtl" :disabled="locked" />
        </label>
        <label v-if="mode === 'fixed'" class="min-w-0 flex-1 basis-28 space-y-1.5 text-xs font-medium">
          <span class="block">{{ t('orbitcard.cacheInterval') }}</span>
          <Input v-model="interval" data-cache-interval inputmode="numeric" :aria-invalid="!validInterval" :disabled="locked" />
        </label>
        <div v-if="editable" class="ml-auto flex flex-wrap justify-end gap-1"
          :class="{ '@max-[36rem]:basis-full': mode === 'fixed' }">
          <Button v-if="changed" type="button" size="sm" variant="ghost" class="h-9" :disabled="busy" @click="restore">{{ t('orbitcard.cancel') }}</Button>
          <Button type="button" size="sm" class="h-9" :class="{ '@max-[36rem]:grow': mode === 'fixed' }"
            :disabled="!canSave" data-cache-save @click="save">
            <Save />{{ t('orbitcard.cacheSave') }}
          </Button>
        </div>
      </div>
      <p v-if="!validTtl || !validInterval" class="text-xs text-destructive" role="alert">{{ t('orbitcard.cacheInvalid') }}</p>
      <p class="text-xs text-muted-foreground">{{ t(pending ? 'orbitcard.cachePending' : 'orbitcard.cacheHint') }}</p>
    </template>
  </section>
</template>
