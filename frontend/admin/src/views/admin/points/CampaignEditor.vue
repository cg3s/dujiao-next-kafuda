<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Gift, ImageOff, Info, LoaderCircle, Save, Upload } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { languages, points, type Campaign, type CampaignInput } from '@/api/points'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { confirmAction } from '@/utils/confirm'
import { getImageUrl, isLocalUploadImage } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import { DEFAULT_UPLOAD_MAX_SIZE_BYTES, formatFileSizeLimit } from '@/utils/upload'
import { campaignInput, validNumber } from './form'

const props = defineProps<{ current?: Campaign; editable: boolean; bonus: number }>()
const emit = defineEmits<{ saved: [row: Campaign] }>()
const draft = defineModel<CampaignInput>('draft', { required: true })
const busy = defineModel<boolean>('busy', { required: true })
const { t } = useI18n()
const auth = useAdminAuthStore()
const canUpload = computed(() => props.editable && auth.hasPermission('POST:/admin/upload'))
const fileInput = ref<HTMLInputElement>()
const uploading = ref(false)
const previewFailed = ref(false)
const image = computed(() => isLocalUploadImage(draft.value.image_url) ? getImageUrl(draft.value.image_url) : '')
watch(image, () => { previewFailed.value = false })
const payload = computed(() => campaignInput(draft.value, props.current))
const summary = computed(() => {
  const c = draft.value
  if (!validNumber(c.per_user_limit) || !validNumber(c.cost)) return t('points.numberHint')
  const cap = t('points.capSummary', { n: c.per_user_limit })
  if (!props.bonus) return cap
  return cap + ' ' + t('points.bonusSummary', { count: Math.min(c.per_user_limit, Math.floor(props.bonus / c.cost)) })
})

async function uploadImage(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || busy.value || uploading.value || !canUpload.value) return
  if (!/\.(png|jpe?g|gif|webp)$/i.test(file.name) || (file.type && !/^image\/(png|jpeg|gif|webp)$/i.test(file.type))) {
    return notifyError(t('points.image.invalid'))
  }
  if (file.size > DEFAULT_UPLOAD_MAX_SIZE_BYTES) {
    return notifyError(t('admin.media.errors.fileTooLarge', { count: 1, max: formatFileSizeLimit(DEFAULT_UPLOAD_MAX_SIZE_BYTES) }))
  }
  const target = draft.value
  const body = new FormData()
  body.append('file', file)
  uploading.value = true
  busy.value = true
  try {
    const result = await adminAPI.upload(body, 'common')
    const url = result.data.data?.url
    if (draft.value !== target || !canUpload.value) return
    if (typeof url !== 'string' || !isLocalUploadImage(url)) return notifyError(t('points.image.invalid'))
    target.image_url = url
  } catch {
    // The API client reports the error. Keep the previously selected cover.
  } finally {
    uploading.value = false
    busy.value = false
  }
}

async function save() {
  if (busy.value || uploading.value || !props.editable) return
  const input = payload.value
  if (!input) return notifyError(t('points.invalid'))
  busy.value = true
  try {
    if ((props.current?.enabled || input.enabled) && !await confirmAction({
      title: t('points.apply'),
      description: [summary.value, t('points.scopeHint')].join('\n'),
    })) return
    emit('saved', await points.saveCampaign(props.current?.id ?? 0, input))
    notifySuccess(t('points.saved'))
  } catch {
    // Keep the existing version until the operator refreshes or a save succeeds.
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="grid min-w-0 gap-4 rounded-2xl border bg-card p-5 shadow-sm" @submit.prevent="save">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">{{ t(current ? 'points.campaign' : 'points.new') }}</h2>
      <label class="flex items-center gap-2">
        <Switch v-model="draft.enabled" :aria-label="t('points.publish')" :disabled="!editable || busy" />
        {{ t('points.publish') }}
      </label>
    </header>
    <fieldset :disabled="!editable || busy" class="grid min-w-0 gap-3">
      <legend class="mb-2">{{ t('points.name') }}</legend>
      <label v-for="lang in languages" :key="lang" class="grid min-w-0 gap-1.5 sm:grid-cols-[6rem_minmax(0,1fr)] sm:items-center">
        <span class="text-xs text-muted-foreground">{{ t('points.languages.' + lang) }}</span>
        <Input v-model="draft.name[lang]" :name="lang" type="text" :placeholder="t('points.nameHint')" />
      </label>
      <div class="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border bg-muted/25 p-3">
        <div class="grid aspect-[5/4] w-28 shrink-0 place-items-center overflow-hidden rounded-lg bg-indigo-500/10 text-indigo-700 dark:text-indigo-300">
          <img v-if="image && !previewFailed" :key="image" :src="image" :alt="t('points.image.title')"
            class="size-full min-h-0 object-contain" @error="previewFailed = true" />
          <div v-else class="grid justify-items-center gap-1 px-1 text-center text-xs">
            <component :is="draft.image_url ? ImageOff : Gift" class="size-6" />
            {{ t(draft.image_url ? 'points.image.failed' : 'points.image.default') }}
          </div>
        </div>
        <div class="grid min-w-0 flex-1 basis-48 gap-1.5">
          <span class="font-medium">{{ t('points.image.title') }}</span>
          <p class="text-xs leading-5 text-muted-foreground">{{ t('points.image.hint') }}</p>
          <div v-if="editable" class="flex flex-wrap items-center gap-1.5">
            <template v-if="canUpload">
              <input ref="fileInput" type="file" class="hidden" :aria-label="t('points.image.title')"
                accept="image/png,image/jpeg,image/gif,image/webp" @change="uploadImage" />
              <Button type="button" variant="outline" size="sm" :disabled="busy || uploading" @click="fileInput?.click()">
                <LoaderCircle v-if="uploading" class="animate-spin" /><Upload v-else />
                {{ t(uploading ? 'points.image.uploading' : draft.image_url ? 'points.image.replace' : 'points.image.upload') }}
              </Button>
            </template>
            <Button v-if="draft.image_url" type="button" variant="ghost" size="sm" :disabled="busy || uploading" @click="draft.image_url = ''">
              {{ t('points.image.clear') }}
            </Button>
          </div>
        </div>
      </div>
      <div class="grid min-w-0 gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1.5">
          {{ t('points.start') }}
          <Input v-model="draft.starts_at" class="w-full" type="date" name="starts_at" required />
        </label>
        <label class="grid min-w-0 gap-1.5">
          {{ t('points.end') }}
          <Input v-model="draft.ends_at" class="w-full" type="date" name="ends_at" :min="draft.starts_at" required />
        </label>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('points.timeHint') }}</p>
      <div class="grid min-w-0 gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 content-between gap-1.5">
          {{ t('points.cost') }}
          <Input v-model.number="draft.cost" type="number" min="1" max="999999" step="1" name="cost" required />
        </label>
        <label class="grid min-w-0 content-between gap-1.5">
          {{ t('points.cap') }}
          <Input v-model.number="draft.per_user_limit" type="number" min="1" max="999999" step="1" name="per_user_limit" required />
        </label>
      </div>
    </fieldset>
    <div class="flex items-start gap-2 rounded-xl bg-indigo-500/10 p-3 text-xs leading-5 text-indigo-800 dark:text-indigo-200" aria-live="polite">
      <Info class="mt-0.5 size-4 shrink-0" />{{ summary }}
    </div>
    <p class="text-xs leading-5 text-muted-foreground">{{ t('points.scopeHint') }}</p>
    <Button v-if="editable" type="submit" :disabled="busy">
      <Save />{{ t('points.saveCampaign') }}
    </Button>
  </form>
</template>
