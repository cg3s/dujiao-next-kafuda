<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { createGroupBuyWriter, type Action } from '@/api/groupBuys'
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { notifySuccess } from '@/utils/notify'

const props = defineProps<{ action: Action }>()
const emit = defineEmits<{ close: [], done: [result: unknown] }>()
const { t } = useI18n()
const reason = ref('')
const pending = ref(false)
const write = createGroupBuyWriter()
async function submit() {
  if (pending.value || !reason.value.trim()) return
  pending.value = true
  try {
    const result = await write(props.action, reason.value)
    notifySuccess(t('admin.common.operationSuccess'))
    emit('done', result)
    emit('close')
  } catch {
    // The API client reports the error. Keep the original action and reason for retry.
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <Dialog :open="true" @update:open="open => !open && !pending && emit('close')">
    <DialogScrollContent>
      <DialogHeader>
        <DialogTitle>{{ action.title }}</DialogTitle>
        <DialogDescription class="whitespace-pre-line break-words">{{ action.description }}</DialogDescription>
      </DialogHeader>
      <label class="grid gap-2 text-sm">
        {{ t('groupBuys.reason') }}
        <Textarea v-model="reason" :disabled="pending" :maxlength="250" :placeholder="t('groupBuys.reasonHint')" />
      </label>
      <DialogFooter>
        <Button variant="outline" :disabled="pending" @click="emit('close')">{{ t('admin.common.cancel') }}</Button>
        <Button :disabled="pending || !reason.trim()" @click="submit">
          {{ t(pending ? 'admin.common.submitting' : 'admin.common.confirm') }}
        </Button>
      </DialogFooter>
    </DialogScrollContent>
  </Dialog>
</template>
