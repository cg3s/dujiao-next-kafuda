<template>
  <section class="theme-float space-y-5 rounded-[22px] bg-card p-5 md:p-6" aria-live="polite">
    <!-- Header & Refresh -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2.5">
        <h2 class="text-lg font-bold tracking-tight">{{ t('hostedRecharge.progress.title') }}</h2>
        <Badge v-if="status && !succeeded" :variant="stageBadgeVariant" size="sm" class="rounded-full">
          {{ t(`hostedRecharge.progress.${status.stage}`) }}
        </Badge>
        <Badge v-if="!succeeded && status?.attempt_no" variant="neutral" size="sm" class="rounded-full">
          {{ t('hostedRecharge.summary.attempt', { count: status.attempt_no }) }}
        </Badge>
      </div>
      <div v-if="!succeeded" class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span v-if="status" class="text-xs text-muted-foreground">
          {{ t('hostedRecharge.progress.updated', { time: formatDate(status.progress_updated_at || status.updated_at) }) }}
        </span>
        <Button type="button" variant="outline" size="sm" class="rounded-full"
          :disabled="submitting" @click="emit('refresh')">
          <RefreshCw class="h-3.5 w-3.5" />
          {{ t('hostedRecharge.progress.refresh') }}
        </Button>
      </div>
    </div>

    <ol v-if="status" class="grid grid-cols-3 py-1" :aria-label="t('hostedRecharge.progress.title')">
      <li v-for="(step, index) in stepperItems" :key="step.key"
        class="relative flex min-w-0 flex-col items-center gap-2 text-center"
        :aria-current="step.state === 'active' ? 'step' : undefined">
        <span v-if="index" aria-hidden="true" class="absolute right-1/2 top-3.5 h-[3px] w-full -translate-y-1/2 rounded-full"
          :class="step.state === 'pending' ? 'bg-border' : 'bg-green-600 dark:bg-emerald-400'" />
        <span aria-hidden="true"
          class="relative z-10 flex size-7 items-center justify-center rounded-full text-xs font-bold transition-colors"
          :class="step.state === 'done'
            ? 'bg-green-600 text-white dark:bg-emerald-400 dark:text-emerald-950'
            : step.state === 'active'
              ? 'bg-primary text-primary-foreground ring-4 ring-primary/10'
              : 'bg-secondary text-muted-foreground ring-1 ring-inset ring-border'">
          <Check v-if="step.state === 'done'" class="size-4" :stroke-width="3" />
          <template v-else>{{ index + 1 }}</template>
        </span>
        <span class="max-w-full text-balance text-xs font-medium leading-5 wrap-anywhere sm:text-sm"
          :class="{ 'text-primary font-semibold': step.state === 'active', 'text-muted-foreground': step.state === 'pending' }">
          {{ t(`hostedRecharge.steps.${step.key}`) }}
          <span v-if="step.state === 'done'" class="sr-only">{{ t('order.status.completed') }}</span>
        </span>
      </li>
    </ol>

    <!-- Status Hint, Granular Progress Stage & Paused Notice -->
    <div v-if="status && !succeeded" class="space-y-2.5 empty:hidden">
      <p v-if="showStageHint" class="text-sm text-foreground leading-relaxed">{{ t(`hostedRecharge.stageHints.${status.stage}`) }}</p>

      <div
        v-if="status.paused"
        class="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50/80 px-3.5 py-2.5 text-xs text-amber-800 dark:border-amber-800/60 dark:bg-amber-950/30 dark:text-amber-300"
        role="status"
      >
        <AlertTriangle class="h-4 w-4 shrink-0 mt-0.5" />
        <span>{{ t('hostedRecharge.summary.pausedNotice') }}</span>
      </div>

      <div
        v-if="progressStageLabel && status.stage === 'recharging'"
        class="inline-flex items-center gap-2 rounded-lg bg-secondary/80 px-3 py-1.5 text-xs font-medium text-foreground"
      >
        <Loader2 class="h-3.5 w-3.5 animate-spin text-primary" />
        <span>{{ progressStageLabel }}</span>
      </div>

      <p
        v-if="status.progress_message"
        class="rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed"
        :class="status.stage === 'resubmit_required' || status.stage === 'manual_review'
          ? 'border-amber-200 bg-amber-50/70 text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/30 dark:text-amber-200'
          : 'border-border bg-secondary/60 text-muted-foreground'"
      >
        {{ status.progress_message }}
      </p>

    </div>

    <p v-if="unavailable && !succeeded" class="rounded-xl bg-secondary/60 px-3.5 py-2.5 text-sm text-muted-foreground">
      {{ t('hostedRecharge.progress.retrying') }}
    </p>
    <p v-else-if="!status" class="text-sm text-muted-foreground">
      {{ t('common.loading') }}
    </p>

    <template v-if="status && succeeded">
      <HostedRechargeSuccess :tier="tier" />
      <dl v-if="status.account_email_masked || status.completed_at || !hideOrderNo"
        class="flex flex-col gap-2 border-t pt-4 text-xs sm:flex-row sm:flex-wrap sm:gap-x-5">
        <div v-if="status.account_email_masked" class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <dt class="inline-flex items-center gap-1.5 text-muted-foreground">
            <UserRound class="size-4" aria-hidden="true" />{{ t('hostedRecharge.summary.targetAccount') }}
          </dt>
          <dd class="font-medium wrap-anywhere">{{ status.account_email_masked }}</dd>
        </div>
        <div v-if="status.completed_at" class="flex flex-wrap items-center gap-x-2 gap-y-1 sm:not-first:border-l sm:not-first:pl-5">
          <dt class="inline-flex items-center gap-1.5 text-muted-foreground">
            <Clock3 class="size-4" aria-hidden="true" />{{ t('hostedRecharge.summary.completedAt') }}
          </dt>
          <dd class="font-medium tabular-nums"><time :datetime="status.completed_at">{{ formatDate(status.completed_at) }}</time></dd>
        </div>
        <div v-if="!hideOrderNo" class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 sm:not-first:border-l sm:not-first:pl-5">
          <dt class="text-muted-foreground">{{ t('hostedRecharge.summary.orderNo') }}</dt>
          <dd class="flex min-w-0 items-center gap-1.5">
            <span class="font-mono font-medium wrap-anywhere">{{ orderNo }}</span>
            <button type="button" class="inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] hover:bg-secondary" @click="copyOrderNo">
              <Check v-if="orderNoCopied" class="size-3 text-emerald-600" />
              <Copy v-else class="size-3" />
              {{ orderNoCopied ? t('hostedRecharge.summary.orderNoCopied') : t('hostedRecharge.summary.copyOrderNo') }}
            </button>
          </dd>
        </div>
      </dl>
    </template>

    <!-- White-Label In-Page Credential Submission Form -->
    <div
      v-if="status?.can_submit_redemption && !status.paused && !unavailable"
      class="rounded-xl border border-border bg-secondary/30 p-4 md:p-5 space-y-4"
    >
      <div :class="status.stage === 'resubmit_required' ? 'space-y-1' : 'sr-only'">
        <h3 class="text-sm font-semibold text-foreground">
          {{ t(status.stage === 'resubmit_required' ? 'hostedRecharge.submit.resubmitTitle' : 'hostedRecharge.submit.title') }}
        </h3>
        <p
          v-if="status.stage === 'resubmit_required'"
          class="text-xs text-amber-700 dark:text-amber-300"
        >
          {{ t('hostedRecharge.submit.resubmitBanner') }}
        </p>
      </div>

      <!-- How-to box for ChatGPT Session JSON -->
      <div class="rounded-lg border border-border/80 bg-background/80 p-3 text-xs text-muted-foreground space-y-1.5 leading-relaxed">
        <div class="font-semibold text-foreground">{{ t('hostedRecharge.submit.howToTitle') }}</div>
        <p>
          {{ t('hostedRecharge.submit.howToStep1Prefix') }}
          <a
            href="https://chatgpt.com"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex items-center gap-1 font-mono font-semibold text-primary underline underline-offset-2"
          >
            https://chatgpt.com
            <ExternalLink class="h-3 w-3" />
          </a>
          {{ t('hostedRecharge.submit.howToStep1Suffix') }}
        </p>
        <p>
          {{ t('hostedRecharge.submit.howToStep2Prefix') }}
          <a
            href="https://chatgpt.com/api/auth/session"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex items-center gap-1 font-mono font-semibold text-primary underline underline-offset-2"
          >
            https://chatgpt.com/api/auth/session
            <ExternalLink class="h-3 w-3" />
          </a>
          {{ t('hostedRecharge.submit.howToStep2Suffix') }}
        </p>
        <p>{{ t('hostedRecharge.submit.howToStep3') }}</p>
      </div>

      <form class="space-y-3" @submit.prevent="handleSubmitCredentials">
        <div class="flex items-center justify-between gap-2">
          <label for="hosted-recharge-session" class="text-xs font-semibold text-foreground">
            {{ t('hostedRecharge.submit.sessionLabel') }}
          </label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            aria-controls="hosted-recharge-session"
            :disabled="submitting"
            @click="showSession = !showSession"
          >
            {{ t(showSession ? 'hostedRecharge.submit.hide' : 'hostedRecharge.submit.show') }}
          </Button>
        </div>

        <Textarea
          id="hosted-recharge-session"
          v-model="sessionInput"
          rows="4"
          autocomplete="off"
          autocorrect="off"
          autocapitalize="off"
          spellcheck="false"
          data-sentry-mask="true"
          data-private="true"
          required
          :aria-invalid="hasSessionInput && !sessionValidation.valid"
          :disabled="submitting"
          :placeholder="t('hostedRecharge.submit.sessionPlaceholder')"
          class="resize-y font-mono text-xs transition-colors"
          :class="[
            { 'session-masked': !showSession },
            hasSessionInput && !sessionValidation.valid
              ? 'border-destructive focus-visible:border-destructive focus-visible:ring-destructive/25'
              : sessionValidation.valid
                ? 'border-emerald-500/70 focus-visible:border-emerald-500'
                : '',
          ]"
        />

        <div
          v-if="hasSessionInput && !sessionValidation.valid && sessionValidation.errorKey"
          role="alert"
          class="flex items-start gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive"
        >
          <AlertCircle class="mt-0.5 h-4 w-4 shrink-0" />
          <span>{{ t(sessionValidation.errorKey) }}</span>
        </div>

        <div
          v-else-if="sessionValidation.valid"
          class="rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2 text-xs dark:border-emerald-800/60 dark:bg-emerald-950/30 space-y-0.5"
        >
          <div class="flex flex-wrap items-center gap-1.5 font-semibold text-emerald-800 dark:text-emerald-200">
            <CheckCircle2 class="h-3.5 w-3.5 shrink-0" />
            <span>
              {{ detectedEmail ? t('hostedRecharge.submit.detectedEmail', { email: detectedEmail }) : t('hostedRecharge.submit.jsonValid') }}
            </span>
            <span
              v-if="detectedEmail"
              class="rounded-full bg-emerald-600/15 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-300"
            >
              {{ t('hostedRecharge.submit.jsonValid') }}
            </span>
          </div>
          <div v-if="detectedEmail" class="text-emerald-700/90 dark:text-emerald-300/80">
            {{ t('hostedRecharge.submit.detectedEmailHint') }}
          </div>
        </div>

        <label class="flex items-start gap-2.5 cursor-pointer select-none">
          <input
            v-model="confirmedEmail"
            type="checkbox"
            class="mt-0.5 h-4 w-4 rounded border-border accent-primary"
            :disabled="submitting"
          />
          <span class="text-xs text-foreground leading-relaxed">
            {{ t('hostedRecharge.submit.confirmCheckbox') }}
          </span>
        </label>

        <p class="text-xs text-muted-foreground leading-relaxed">
          {{ t('hostedRecharge.submit.privacy') }}
        </p>

        <div class="flex flex-wrap items-center gap-3 pt-1">
          <Button
            type="submit"
            class="rounded-full font-semibold"
            :disabled="submitting || !sessionValidation.valid || !confirmedEmail"
          >
            <Loader2 v-if="submitting" class="h-4 w-4 animate-spin" />
            {{
              submitting
                ? t('hostedRecharge.submit.submitting')
                : t(status.stage === 'resubmit_required' ? 'hostedRecharge.submit.resubmitButton' : 'hostedRecharge.submit.submitButton')
            }}
          </Button>
        </div>
      </form>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { AlertCircle, AlertTriangle, Check, CheckCircle2, Clock3, Copy, ExternalLink, Loader2, RefreshCw, UserRound } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { adminAssistOrderAPI, guestOrderAPI, userOrderAPI } from '../api'
import { ApiRequestError } from '../api/client'
import { toast } from '../composables/useToast'
import {
  hostedRechargeSteps,
  validateHostedSessionJson,
  type HostedRechargeStatus,
} from '../utils/hostedRechargeStatus'
import type { HostedRechargeTier } from '../utils/orderPresentation'
import HostedRechargeSuccess from './HostedRechargeSuccess.vue'

const props = defineProps<{
  orderNo: string
  tier: HostedRechargeTier
  hideOrderNo?: boolean
  status: HostedRechargeStatus | null
  unavailable: boolean
  formatDate: (value: string) => string
  guestAuth?: { email: string; order_password: string }
  adminAssist?: boolean
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
}>()

const { t, te } = useI18n()
const succeeded = computed(() => props.status?.stage === 'succeeded')
const submitting = ref(false)
const sessionInput = ref('')
const showSession = ref(false)
const confirmedEmail = ref(false)
const orderNoCopied = ref(false)
let disposed = false

watch(() => props.orderNo, () => {
  sessionInput.value = ''
  showSession.value = false
  confirmedEmail.value = false
})

watch(() => props.status?.can_submit_redemption, (canSubmit) => {
  if (!canSubmit) {
    sessionInput.value = ''
    showSession.value = false
    confirmedEmail.value = false
  }
})

onScopeDispose(() => {
  disposed = true
  sessionInput.value = ''
  confirmedEmail.value = false
})

const hasSessionInput = computed(() => sessionInput.value.trim().length > 0)

// Local-only JSON structure validation and email preview before submitting credentials.
const sessionValidation = computed(() => validateHostedSessionJson(sessionInput.value))
const detectedEmail = computed(() => sessionValidation.value.email)

const progressStageLabel = computed(() => {
  const stage = props.status?.progress_stage?.trim()
  if (!stage) return ''
  const key = `hostedRecharge.progressStages.${stage}`
  return te(key) ? t(key) : ''
})

// The current step and the form already explain the action. Keep service messages and exceptions visible.
const showStageHint = computed(() => {
  const status = props.status
  if (!status || ['succeeded', 'refunded', 'closed'].includes(status.stage)) return false
  return !status.can_submit_redemption || !['waiting_submit', 'resubmit_required'].includes(status.stage)
})

const stepperItems = computed(() => props.status ? hostedRechargeSteps(props.status.stage) : [])

const stageBadgeVariant = computed<'warning' | 'destructive' | 'info' | 'neutral'>(() => {
  switch (props.status?.stage) {
    case 'resubmit_required':
    case 'procurement_blocked':
    case 'manual_review':
      return 'warning'
    case 'closed':
    case 'refunded':
      return 'neutral'
    case 'refunding':
      return 'destructive'
    default:
      return 'info'
  }
})

const handleSubmitCredentials = async () => {
  const raw = sessionInput.value.trim()
  if (!props.status?.can_submit_redemption || !raw || !confirmedEmail.value || submitting.value) return
  const check = validateHostedSessionJson(raw)
  if (!check.valid) {
    if (check.errorKey) {
      toast.error(t(check.errorKey))
    }
    return
  }

  // Clear raw credentials from memory immediately before dispatching network request.
  sessionInput.value = ''
  showSession.value = false
  submitting.value = true
  try {
    const payload = {
      credential_mode: 'session',
      session: raw,
      customer_confirmed_email: true,
    }
    if (props.adminAssist) {
      await adminAssistOrderAPI.submitHostedRecharge(props.orderNo, payload)
    } else if (props.guestAuth) {
      await guestOrderAPI.submitHostedRecharge(props.orderNo, payload, props.guestAuth)
    } else {
      await userOrderAPI.submitHostedRecharge(props.orderNo, payload)
    }
    if (disposed) return
    confirmedEmail.value = false
    toast.success(t('hostedRecharge.submit.accepted'))
    emit('refresh')
  } catch (error) {
    if (disposed) return
    toast.error(error instanceof ApiRequestError ? error.message : t('hostedRecharge.submit.failed'))
    emit('refresh')
  } finally {
    submitting.value = false
  }
}

const copyOrderNo = async () => {
  if (!props.orderNo) return
  try {
    await navigator.clipboard.writeText(props.orderNo)
    orderNoCopied.value = true
    setTimeout(() => {
      orderNoCopied.value = false
    }, 2000)
  } catch {
    // Ignore clipboard rejection in restricted contexts.
  }
}
</script>

<style scoped>
.session-masked:not(:placeholder-shown) {
  -webkit-text-security: disc;
}

@supports not (-webkit-text-security: disc) {
  .session-masked:not(:placeholder-shown),
  .session-masked::selection {
    color: transparent;
  }

  .session-masked {
    caret-color: var(--ui-text-primary);
  }
}
</style>
