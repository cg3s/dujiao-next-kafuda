<template>
  <section class="space-y-3.5">
    <QuoteModeSwitch v-if="!reissue" v-model="invoiceRequested" />
    <div class="flex flex-wrap items-center justify-between gap-2">
      <p v-if="!reissue && !invoiceRequested" class="text-xs leading-relaxed text-muted-foreground">
        {{ t('quote.personalHint') }} {{ t('quote.personalExtra') }}
      </p>
      <div v-else class="inline-flex flex-wrap items-center gap-2 text-sm font-semibold text-foreground">
        <label v-if="reissue" class="inline-flex cursor-pointer items-center gap-2">
          <Checkbox :model-value="invoiceRequested" @update:model-value="invoiceRequested = Boolean($event)" />
          <span>{{ t('invoice.reissue.toggle') }}</span>
        </label>
        <span v-else>{{ t('invoice.checkoutToggle') }}</span>
        <span v-if="premiumRate > 0" class="rounded-full bg-secondary px-2 py-0.5 text-[11px] tabular-nums">
          {{ t('invoice.premiumLabel', { rate: premiumRate }) }}
        </span>
        <span class="rounded-full bg-secondary px-2 py-0.5 text-[11px] tabular-nums">
          {{ t('invoice.taxRate', { rate }) }}
        </span>
      </div>
      <RouterLink to="/invoice" class="text-xs font-medium text-muted-foreground hover:text-foreground">
        {{ t('invoice.viewPolicyAndCalc') }} →
      </RouterLink>
    </div>
    <p v-if="reissue || invoiceRequested" class="text-xs leading-relaxed text-muted-foreground">
      {{ t(reissue ? 'invoice.reissue.hint' : 'invoice.checkoutHint') }}
      <span v-if="premiumRate > 0">{{ t('invoice.premiumHint', { rate: premiumRate }) }}</span>
    </p>
    <div v-if="invoiceRequested" class="grid grid-cols-1 gap-3 pt-1 sm:grid-cols-2">
      <div class="sm:col-span-2">
        <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.type') }} *</label>
        <div class="grid gap-2.5 sm:grid-cols-2">
          <button
            type="button"
            class="flex items-center justify-between gap-2 rounded-[11px] border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
            :class="invoiceType === 'normal' ? 'border-foreground bg-secondary text-foreground' : 'border-border bg-background text-muted-foreground hover:border-foreground/40 hover:text-foreground'"
            :aria-pressed="invoiceType === 'normal'"
            @click="invoiceType = 'normal'"
          >
            <span class="min-w-0 break-words">{{ t('invoice.types.normal') }}</span>
            <span class="shrink-0 font-mono text-[11px]">{{ invoiceNormalRatePercent }}%</span>
          </button>
          <button
            type="button"
            class="flex items-center justify-between gap-2 rounded-[11px] border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
            :class="invoiceType === 'special' ? 'border-foreground bg-secondary text-foreground' : 'border-border bg-background text-muted-foreground hover:border-foreground/40 hover:text-foreground'"
            :aria-pressed="invoiceType === 'special'"
            @click="invoiceType = 'special'"
          >
            <span class="min-w-0 break-words">{{ t('invoice.types.special') }}</span>
            <span class="shrink-0 font-mono text-[11px]">{{ invoiceSpecialRatePercent }}%</span>
          </button>
        </div>
      </div>
      <div class="relative">
        <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.title') }} *</label>
        <Input
          v-model="invoiceTitle"
          maxlength="120"
          autocomplete="off"
          class="h-10 rounded-[11px]"
          :placeholder="t('invoice.fields.titlePlaceholder')"
          @input="handleInvoiceTitleInput"
          @focus="handleInvoiceTitleFocus"
          @blur="handleInvoiceTitleBlur"
          @keydown="handleInvoiceTitleKeydown"
        />
        <div
          v-if="invoiceTitleDropdownOpen && (invoiceTitleSuggestions.length > 0 || invoiceTitleSearching)"
          class="absolute left-0 right-0 top-full z-30 mt-1 max-h-60 overflow-y-auto rounded-2xl border border-border bg-popover p-1 shadow-lg"
        >
          <div v-if="invoiceTitleSearching && invoiceTitleSuggestions.length === 0" class="px-3 py-2 text-xs text-muted-foreground">
            {{ t('invoice.fields.searchingTitles') }}
          </div>
          <button
            v-for="(item, idx) in invoiceTitleSuggestions"
            :key="`${item.title}-${item.tax_no}-${idx}`"
            type="button"
            class="flex w-full flex-col gap-0.5 rounded-xl px-3 py-2 text-left transition-colors"
            :class="idx === invoiceTitleActiveIndex ? 'bg-secondary text-foreground' : 'hover:bg-secondary/60'"
            @mousedown.prevent="selectInvoiceTitleSuggestion(item)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-xs font-semibold text-foreground">{{ item.title }}</span>
              <span class="shrink-0 rounded bg-secondary px-1.5 py-0.5 text-[10px] text-muted-foreground">
                {{ item.source === 'external' ? t('invoice.fields.sourceExternal') : t('invoice.fields.sourceHistory') }}
              </span>
            </div>
            <span v-if="item.tax_no" class="font-mono text-[11px] text-muted-foreground">{{ item.tax_no }}</span>
          </button>
        </div>
      </div>
      <div>
        <label class="mb-1 block text-xs font-medium text-muted-foreground">
          {{ t('invoice.fields.taxNo') }} *
        </label>
        <Input
          v-model="invoiceTaxNo"
          maxlength="64"
          class="h-10 rounded-[11px]"
          :placeholder="t('invoice.fields.taxNoPlaceholder')"
        />
      </div>
      <div>
        <div class="mb-1 flex items-center justify-between gap-2">
          <label class="text-xs font-medium text-muted-foreground">{{ t('invoice.fields.email') }} *</label>
          <label
            v-if="canSyncInvoiceEmail"
            class="inline-flex cursor-pointer select-none items-center gap-1.5 text-[11px] font-medium text-foreground"
          >
            <Checkbox
              :model-value="invoiceSyncEmail"
              @update:model-value="invoiceSyncEmail = Boolean($event)"
            />
            <span>{{ member ? t('invoice.fields.syncAccountEmail') : t('invoice.fields.syncGuestEmail') }}</span>
          </label>
        </div>
        <Input
          v-model="invoiceEmail"
          maxlength="160"
          type="email"
          class="h-10 rounded-[11px]"
          :disabled="canSyncInvoiceEmail && invoiceSyncEmail"
          :placeholder="invoiceSyncEmail && !member ? t('invoice.fields.syncGuestEmailPlaceholder') : t('invoice.fields.emailPlaceholder')"
        />
      </div>
      <div>
        <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.remark') }}</label>
        <Input v-model="invoiceRemark" maxlength="300" class="h-10 rounded-[11px]" :placeholder="t('invoice.fields.remarkPlaceholder')" />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import QuoteModeSwitch from '@/components/QuoteModeSwitch.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import type { InvoiceFormState } from '@/composables/useInvoiceForm'

const { t } = useI18n()
const props = defineProps<{ form: InvoiceFormState; rate: number; premiumRate: number; reissue?: boolean }>()
const {
  member, invoiceRequested, invoiceType, invoiceNormalRatePercent, invoiceSpecialRatePercent, invoiceTitle, invoiceTaxNo,
  invoiceTitleSuggestions, invoiceTitleSearching, invoiceTitleDropdownOpen, invoiceTitleActiveIndex,
  handleInvoiceTitleInput, handleInvoiceTitleFocus, handleInvoiceTitleBlur, handleInvoiceTitleKeydown, selectInvoiceTitleSuggestion,
  invoiceEmail, invoiceSyncEmail, canSyncInvoiceEmail, invoiceRemark,
} = props.form
</script>
