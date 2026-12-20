<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Eye } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { deliveryPreviewStages, gptDeliveryModules, resolveGPTDeliveryModule } from '../../../../../shared/deliveryUI'

const selection = defineModel<string>({ required: true })
const props = defineProps<{ hosted: boolean; billing: boolean }>()
const { t, locale } = useI18n()
const preview = ref(false)
const stage = ref<typeof deliveryPreviewStages[number]>('waiting_submit')
const previewURL = computed(() => {
  // The preview belongs to the storefront, independently of the runtime admin base.
  const url = new URL('/', window.location.origin)
  if (import.meta.env.DEV && url.port === '5174') url.port = '5173'
  url.search = new URLSearchParams({
    delivery_ui_preview: resolveGPTDeliveryModule(selection.value),
    locale: locale.value,
    mode: props.hosted ? 'hosted' : 'direct',
    stage: stage.value,
    billing: props.billing ? '1' : '0',
  }).toString()
  return url.href
})
</script>

<template>
  <div class="col-span-1 space-y-1.5" :class="{ 'md:col-span-2': preview }">
    <Label for="delivery-ui-module" class="text-xs text-muted-foreground">{{ t('admin.products.form.deliveryUI') }}</Label>
    <div class="flex items-center gap-2">
      <Select :model-value="selection || 'default'" @update:model-value="value => selection = value === 'default' ? '' : String(value)">
        <SelectTrigger id="delivery-ui-module" class="h-9 min-w-0 flex-1" aria-describedby="delivery-ui-tip">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="default">{{ t('admin.products.form.deliveryUIDefault') }}</SelectItem>
          <SelectItem v-for="module in gptDeliveryModules" :key="module.id" :value="module.id">{{ t(module.label) }}</SelectItem>
        </SelectContent>
      </Select>
      <Button type="button" variant="outline" size="sm" class="h-9" aria-controls="delivery-preview" :aria-expanded="preview" @click="preview = !preview">
        <Eye class="size-4" />
        {{ t(preview ? 'admin.products.form.deliveryUIHide' : 'admin.products.form.deliveryUIPreview') }}
      </Button>
    </div>
    <p id="delivery-ui-tip" class="text-xs text-muted-foreground">{{ t('admin.products.form.deliveryUITip') }}</p>
    <div v-if="preview" id="delivery-preview" class="mt-3 space-y-3 rounded-xl border bg-muted/20 p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="text-xs text-muted-foreground">{{ t('admin.products.form.deliveryUISample') }}</span>
        <div class="flex flex-wrap gap-1">
          <Button v-for="item in deliveryPreviewStages" :key="item" type="button" size="sm"
            :variant="stage === item ? 'secondary' : 'ghost'" :aria-pressed="stage === item" @click="stage = item">
            {{ t(`admin.products.form.deliveryUIStages.${item}`) }}
          </Button>
        </div>
      </div>
      <iframe :src="previewURL" :title="t('admin.products.form.deliveryUIPreview')" referrerpolicy="no-referrer"
        class="h-[min(55vh,38rem)] w-full rounded-lg border bg-background" />
    </div>
  </div>
</template>
