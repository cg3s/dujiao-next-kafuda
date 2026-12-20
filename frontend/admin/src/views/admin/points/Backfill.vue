<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { points, type GrantPreview, type GrantResult } from '@/api/points'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter, DialogDescription } from '@/components/ui/dialog'

const props = defineProps<{ disabled: boolean; amount: number }>()
const { t } = useI18n()
const open = ref(false)
const busy = ref(false)
const preview = ref<GrantPreview>()
const result = ref<GrantResult>()
function close() {
  if (busy.value) return
  open.value = false
  preview.value = undefined
  result.value = undefined
}
async function load() {
  if (busy.value || props.disabled) return
  busy.value = true
  try {
    const row = await points.preview()
    preview.value = row
    result.value = undefined
    open.value = true
  } catch {
    preview.value = undefined
  } finally {
    busy.value = false
  }
}

async function grant() {
  const row = preview.value
  if (props.disabled || busy.value || !row?.count || !row.token || props.amount !== row.points) return
  busy.value = true
  try {
    result.value = await points.backfill(row.token)
  } catch {
    open.value = false
  } finally {
    // Do not replay a consumed or expired preview after a network interruption.
    preview.value = undefined
    busy.value = false
  }
}
</script>

<template>
  <Button variant="outline" type="button" :disabled="disabled || busy" @click="load">
    {{ t('points.preview') }}
  </Button>
  <Dialog :open="open" @update:open="close">
    <DialogContent class="max-h-[90dvh] max-w-[min(95vw,29rem)] overflow-y-auto rounded-2xl">
      <DialogHeader>
        <DialogTitle>{{ t(result ? 'points.granted' : 'points.preview') }}</DialogTitle>
        <DialogDescription>{{ t('points.previewHint') }}</DialogDescription>
      </DialogHeader>
      <dl class="grid gap-3 rounded-xl bg-muted/50 p-4 text-sm">
        <div v-for="key in (['count', 'points', 'total'] as const)" :key="key" class="flex justify-between gap-2">
          <dt class="text-muted-foreground">{{ t('points.' + key) }}</dt>
          <dd class="font-semibold tabular-nums">{{ (result ?? preview)?.[key] }}</dd>
        </div>
      </dl>
      <p v-if="preview" class="text-xs leading-5 text-muted-foreground">
        {{ t(!preview.count ? 'points.none' : amount !== preview.points ? 'points.stale' : 'points.grantWarning') }}
      </p>
      <p v-if="(result ?? preview)?.more" class="text-xs leading-5 text-muted-foreground">{{ t('points.more') }}</p>
      <DialogFooter class="gap-y-2">
        <Button variant="outline" :disabled="busy" @click="close">{{ t(result ? 'points.close' : 'admin.common.cancel') }}</Button>
        <Button v-if="result?.more" :disabled="disabled || busy" @click="load">{{ t('points.nextPreview') }}</Button>
        <Button v-else-if="preview?.count" :disabled="disabled || busy || amount !== preview.points || !preview.token" @click="grant">
          {{ t('points.confirmGrant') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
