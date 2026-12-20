<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { LockKeyhole, Upload } from 'lucide-vue-next'
import { points, type Campaign } from '@/api/points'
import { useAdminAuthStore } from '@/stores/auth'
import { getLocalizedText } from '@/utils/format'
import { notifySuccess } from '@/utils/notify'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter, DialogDescription } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'
import { parseCodes } from './form'

const props = defineProps<{ campaign: Campaign; disabled: boolean }>()
const emit = defineEmits<{ imported: [] }>()
const auth = useAdminAuthStore()
const { t } = useI18n()
const open = ref(false)
const busy = ref(false)
const raw = ref('')
const parsed = computed(() => parseCodes(raw.value))
const canImport = computed(() => auth.hasPermission('POST:/admin/points/campaigns/:id/import'))
const counts = ['remaining_stock', 'issued_count', 'total_stock'] as const
const ready = computed(() => !props.disabled && !busy.value && canImport.value && parsed.value.codes.length > 0 && !parsed.value.invalid)
function close() {
  if (busy.value) return
  raw.value = ''
  open.value = false
}
async function submit() {
  if (!ready.value) return
  busy.value = true
  try {
    const result = await points.importCodes(props.campaign.id, parsed.value.codes)
    emit('imported')
    notifySuccess(t('points.importedHint', { imported: result.imported, duplicates: result.duplicates }))
    open.value = false
    raw.value = ''
  } catch {
    // Errors are handled by the API client. Closing this dialog clears the draft.
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="grid min-w-0 gap-4 rounded-2xl border bg-card p-5 shadow-sm">
    <h2 class="break-words font-semibold">{{ t('points.inventory') }} · {{ getLocalizedText(campaign.name) }}</h2>
    <dl class="grid grid-cols-3 gap-3">
      <div v-for="key in counts" :key="key">
        <dt class="text-xs text-muted-foreground">{{ t('points.' + key) }}</dt>
        <dd class="mt-1 break-words text-xl font-bold tabular-nums" :class="{ 'text-indigo-600 dark:text-indigo-300': key === 'remaining_stock' }">
          {{ campaign[key] }}
        </dd>
      </div>
    </dl>
    <p class="flex gap-1.5 text-xs leading-5 text-muted-foreground">
      <LockKeyhole class="mt-0.5 size-4 shrink-0" />{{ t('points.privacy') }}
    </p>
    <Button v-if="canImport" variant="outline" type="button" :disabled="disabled" @click="open = true">
      <Upload />{{ t('points.import') }}
    </Button>
    <Dialog v-if="canImport" :open="open" @update:open="close">
      <DialogContent class="max-h-[90dvh] max-w-[min(95vw,34rem)] overflow-y-auto rounded-2xl">
        <DialogHeader>
          <DialogTitle>{{ t('points.import') }}</DialogTitle>
          <DialogDescription class="break-words">#{{ campaign.id }} · {{ getLocalizedText(campaign.name) }}</DialogDescription>
        </DialogHeader>
        <label class="grid gap-2 text-sm">
          {{ t('points.codes') }}
          <Textarea v-model="raw" class="min-h-44 font-mono" autocomplete="off" autocapitalize="off" spellcheck="false"
            :disabled="busy" :placeholder="t('points.codesHint')" />
        </label>
        <p class="text-sm tabular-nums" aria-live="polite">
          {{ t('points.localCount', { rows: parsed.codes.length, unique: parsed.unique }) }}
        </p>
        <p class="text-xs leading-5" :class="parsed.invalid ? 'text-destructive' : 'text-muted-foreground'">{{ t('points.limits') }}</p>
        <DialogFooter class="gap-y-2">
          <Button variant="outline" :disabled="busy" @click="close">{{ t('admin.common.cancel') }}</Button>
          <Button :disabled="!ready" @click="submit">{{ t('points.confirmImport') }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </section>
</template>
