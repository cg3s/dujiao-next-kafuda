<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowRight, Link2, UserRoundCheck } from 'lucide-vue-next'
import { DialogRoot, DialogTrigger, DialogPortal, DialogOverlay, DialogContent, DialogTitle, DialogDescription } from 'reka-ui'
import { useGuestOrderClaim, type GuestClaimProps } from '../composables/useGuestOrderClaim'
import { useAppStore } from '../stores/app'
import FormField from './FormField.vue'
import { Button } from './ui/button'
import { Input } from './ui/input'

const props = defineProps<GuestClaimProps>()
const { t } = useI18n()
const app = useAppStore()
const {
  auth, visible, open, setOpen, returnQuery, number, email, mode, manualOrderNo, manualEmail, manualPassword,
  code, needsCode, sent, cooldown, canSend, canSubmit, sending, submitting, busy, error, request,
} = useGuestOrderClaim(props)
</script>

<template>
  <div v-if="visible" :class="order ? 'flex flex-wrap items-center justify-between gap-3 rounded-2xl border bg-card p-4 sm:px-5' : '@container'">
    <div v-if="order" class="flex min-w-0 flex-1 basis-56 items-center gap-3">
      <span class="grid size-10 shrink-0 place-items-center rounded-full bg-primary/10 text-primary">
        <UserRoundCheck aria-hidden="true" class="size-5" />
      </span>
      <div>
        <p class="text-sm font-bold">{{ t('guestClaim.title') }}</p>
        <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
          {{ t(auth.isAuthenticated ? 'guestClaim.signedInHint' : app.autoClaimGuestOrdersEnabled && app.config?.registration_enabled !== false
            && app.config?.email_verification_enabled !== false ? 'guestClaim.registerHint' : 'guestClaim.signInHint') }}
        </p>
      </div>
    </div>
    <div v-if="!auth.isAuthenticated" class="flex flex-wrap items-center gap-2">
      <Button as-child class="rounded-full">
        <RouterLink :to="{ path: '/auth/login', query: returnQuery }">{{ t('auth.login.submit') }}</RouterLink>
      </Button>
      <Button v-if="app.config?.registration_enabled !== false" as-child variant="outline" class="rounded-full">
        <RouterLink :to="{ path: '/auth/register', query: returnQuery }">{{ t('auth.register.create') }}</RouterLink>
      </Button>
    </div>
    <DialogRoot v-else :open="open" @update:open="setOpen">
      <DialogTrigger v-if="order" as-child>
        <Button type="button" class="rounded-full">
          <Link2 aria-hidden="true" />{{ t('guestClaim.link') }}
        </Button>
      </DialogTrigger>
      <DialogTrigger
        v-else
        data-guest-claim-guide
        class="group grid w-full grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-2.5 px-3.5 py-3 text-left
          rounded-[17px] border border-emerald-500/25 bg-linear-105 from-emerald-50 to-teal-50/40
          dark:border-emerald-400/25 dark:from-emerald-950/55 dark:to-card
          focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-600 dark:focus-visible:outline-emerald-400
          @lg:min-h-[86px] @lg:grid-cols-[auto_minmax(0,1fr)_auto] @lg:gap-x-3.5 @lg:px-[18px]"
      >
        <svg viewBox="0 0 54 54" fill="none" aria-hidden="true" class="size-[42px] text-emerald-700 dark:text-emerald-300 @lg:size-[50px]">
          <rect x="7" y="6" width="29" height="38" rx="6" fill="currentColor" opacity=".18" transform="rotate(-12 21 25)" />
          <g transform="rotate(7 28 25)" stroke="currentColor">
            <rect x="13.5" y="5" width="29" height="38" rx="5.5" class="fill-card" stroke-width="1.9" />
            <path d="M20 15h15M20 21h11M20 30h6" stroke-width="2.4" stroke-linecap="round" />
          </g>
          <circle cx="39" cy="39" r="12" fill="#0d8a62" />
          <path d="M33.8 39h10.4M39 33.8v10.4" stroke="white" stroke-width="2.4" stroke-linecap="round" />
        </svg>
        <span class="grid gap-1">
          <strong class="text-sm text-foreground @lg:text-[15px]">{{ t('guestClaim.guideTitle') }}</strong>
          <span class="text-xs leading-relaxed text-ink-secondary">{{ t('guestClaim.guideDescription') }}</span>
        </span>
        <span class="col-span-full inline-flex min-h-11 items-center justify-center gap-1.5 rounded-full px-4 text-[13px] font-semibold
          bg-emerald-600 text-white transition-colors group-hover:bg-emerald-700 group-active:bg-emerald-800 @lg:col-auto @lg:min-h-[38px]">
          {{ t('guestClaim.guideAction') }}<ArrowRight aria-hidden="true" class="size-4" />
        </span>
      </DialogTrigger>
      <DialogPortal>
        <DialogOverlay class="fixed inset-0 z-[10002] bg-black/35 backdrop-blur-sm" />
        <DialogContent class="fixed left-1/2 top-1/2 z-[10003] max-h-[90dvh] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-3xl border bg-card p-5 text-card-foreground shadow-xl sm:p-6">
          <DialogTitle class="text-lg font-bold">{{ t('guestClaim.title') }}</DialogTitle>
          <DialogDescription class="mt-2 text-sm leading-relaxed text-muted-foreground">
            {{ t(mode === 'unverified' ? 'guestClaim.unverified' : 'guestClaim.notice') }}
          </DialogDescription>
          <form autocomplete="off" class="mt-5 space-y-4" @submit.prevent="request('claim')">
            <template v-if="mode !== 'unverified'">
              <div class="space-y-2 rounded-xl bg-muted p-3 text-sm">
                <p class="flex justify-between gap-3"><span class="shrink-0 text-muted-foreground">{{ t('guestClaim.account') }}</span>
                  <strong class="break-all">{{ auth.user.email }}</strong></p>
                <p v-if="order" class="flex justify-between gap-3"><span class="shrink-0 text-muted-foreground">{{ t('orders.orderNo') }}</span>
                  <span class="break-all font-mono">{{ number }}</span></p>
              </div>
              <template v-if="!order">
                <FormField v-slot="{ id }" :label="t('orders.orderNo')" required>
                  <Input :id="id" v-model="manualOrderNo" required class="h-11" :disabled="busy" :placeholder="t('guestClaim.orderNoHint')" />
                </FormField>
                <FormField v-slot="{ id }" :label="t('guestClaim.email')" required>
                  <Input :id="id" v-model="manualEmail" type="email" required class="h-11" :disabled="busy" :placeholder="t('guestOrders.emailPlaceholder')" />
                </FormField>
                <FormField v-slot="{ id }" :label="t('guestOrders.passwordPlaceholder')" required>
                  <Input :id="id" v-model="manualPassword" type="password" autocomplete="off" required class="h-11" :disabled="busy" :placeholder="t('guestClaim.passwordHint')" />
                </FormField>
              </template>
              <div v-if="needsCode" class="space-y-3">
                <p class="break-words text-sm leading-relaxed text-muted-foreground" role="status">
                  {{ t(sent ? 'guestClaim.codeSent' : 'guestClaim.codeHint', { email }) }}
                </p>
                <FormField v-slot="{ id }" :label="t('auth.register.codeLabel')" required>
                  <div class="flex items-center gap-2">
                    <Input :id="id" v-model="code" type="text" inputmode="numeric" autocomplete="one-time-code" required
                      maxlength="10" class="h-11" :disabled="busy" :placeholder="t('auth.register.codePlaceholder')" />
                    <Button type="button" class="h-11" variant="outline" :disabled="busy || !canSend" @click="request('code')">
                      {{ cooldown > 0 ? t('auth.common.countdown', { seconds: cooldown }) : t(sending ? 'guestClaim.sending' : 'auth.common.sendCode') }}
                    </Button>
                  </div>
                </FormField>
              </div>
            </template>
            <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
            <div class="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="secondary" class="rounded-full" :disabled="busy" @click="setOpen(false)">{{ t('common.cancel') }}</Button>
              <Button v-if="mode === 'unverified'" as-child class="rounded-full">
                <RouterLink to="/me/security">{{ t('personalCenter.tabs.security') }}</RouterLink>
              </Button>
              <Button v-else type="submit" class="rounded-full" :disabled="busy || !canSubmit">
                {{ t(submitting ? 'guestClaim.linking' : 'guestClaim.confirm') }}
              </Button>
            </div>
          </form>
        </DialogContent>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>
