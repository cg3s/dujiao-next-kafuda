<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Save } from 'lucide-vue-next'
import { flags, groupBuys, type Action, type Controls } from '@/api/groupBuys'
import { useAdminAuthStore } from '@/stores/auth'
import { groupBuyPermission } from '@/utils/groupBuyPermissions'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import ConfirmChange from './ConfirmChange.vue'

const { t } = useI18n()
const auth = useAdminAuthStore()
const editable = computed(() => auth.hasPermission(groupBuyPermission('controls', 'PUT')))
const saved = ref<Controls>()
const form = ref<Controls>()
const action = ref<Action>()
const loading = ref(false)
const changes = computed(() => flags.filter(key => form.value?.[key] !== saved.value?.[key]))
async function load() {
  loading.value = true
  form.value = undefined
  try {
    const result = await groupBuys.controls()
    const value = { ...result, mine_menu_enabled: result.mine_menu_enabled !== false }
    saved.value = value
    form.value = { ...value }
  } catch {
    saved.value = undefined
  } finally {
    loading.value = false
  }
}
function confirm() {
  if (!form.value || !editable.value || !changes.value.length) return
  const description = changes.value.map(key => t('groupBuys.' + key) + ' · '
    + t(form.value?.[key] ? 'admin.common.enabled' : 'admin.common.disabled')).join('\n')
  action.value = {
    path: 'controls', method: 'put', body: { ...form.value },
    title: t('groupBuys.apply'),
    description: description + '\n\n' + t('groupBuys.warning'),
  }
}
onMounted(load)
</script>

<template>
  <section class="mx-auto max-w-3xl rounded-xl border bg-card p-5">
    <div class="flex items-center justify-between gap-4">
      <h2 class="font-semibold">{{ t('groupBuys.controls') }}</h2>
      <Button v-if="editable && form" :disabled="!changes.length" @click="confirm">
        <Save class="size-4" />{{ t('admin.common.save') }}
      </Button>
      <Button v-else variant="outline" :disabled="loading" @click="load">{{ t('admin.common.refresh') }}</Button>
    </div>
    <p class="mb-4 mt-2 rounded-lg bg-muted p-3 text-muted-foreground">{{ t('groupBuys.warning') }}</p>
    <div v-if="form" class="divide-y">
      <label v-for="key in flags" :key="key" class="flex items-center justify-between gap-6 py-4">
        <span>
          <span class="font-medium" :class="{ 'text-destructive': key === 'frozen' }">{{ t('groupBuys.' + key) }}</span>
          <span class="mt-1 block text-muted-foreground">{{ t('groupBuys.' + key + 'Hint') }}</span>
        </span>
        <Switch v-model="form[key]" :aria-label="t('groupBuys.' + key)" :disabled="!editable" />
      </label>
    </div>
    <p v-else class="py-6 text-center text-muted-foreground">{{ t(loading ? 'admin.common.loading' : 'groupBuys.failed') }}</p>
    <ConfirmChange v-if="action" :action="action" @done="load" @close="action = undefined" />
  </section>
</template>
