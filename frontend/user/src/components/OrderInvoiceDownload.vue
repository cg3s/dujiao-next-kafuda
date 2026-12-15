<template>
  <Button v-if="state === 'ready'" type="button" size="sm" variant="outline"
    class="shrink-0 rounded-full border-primary/30 text-primary hover:bg-primary/10 hover:text-primary"
    :disabled="downloading" :aria-busy="downloading" @click="emit('download')">
    <LoaderCircle v-if="downloading" class="size-4 animate-spin" aria-hidden="true" />
    <Download v-else class="size-4" aria-hidden="true" />
    {{ downloading ? t('invoice.downloading') : t('invoice.downloadFile') }}
  </Button>
  <span v-else-if="state === 'missing'" class="text-xs text-muted-foreground">{{ t('invoice.fileMissing') }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Download, LoaderCircle } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { invoiceDownloadState, type OrderDisplayData } from '../utils/orderPresentation'

const props = defineProps<{ order: OrderDisplayData; downloading: boolean; adminAssist?: boolean }>()
const emit = defineEmits<{ download: [] }>()
const { t } = useI18n()
const state = computed(() => invoiceDownloadState(props.order, props.adminAssist))
</script>
