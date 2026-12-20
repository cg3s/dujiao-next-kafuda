<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Link2, UserRoundCheck } from 'lucide-vue-next'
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
  <div v-if="visible" :class="order && 'flex flex-wrap items-center justify-between gap-3 rounded-2xl border bg-card p-4 sm:px-5'">
    <div v-if="order" class="flex min-w-0 flex-1 basis-56 items-center gap-3">
      <span class="grid size-10 shrink-0 place-items-center rounded-full bg-primary/10 text-primary">
        <UserRoundCheck aria-hidden="true" class="size-5" />
      </span>
      <div>
        <p class="text-sm font-bold">{{ t('guestClaim.title') }}</p>
        <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
          {{ t(auth.isAuthenticated ? 'guestClaim.signedInHint' : app.config?.registration_enabled !== false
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
      <DialogTrigger as-child>
        <Button type="button" :variant="order ? 'default' : 'outline'" :size="order ? 'default' : 'sm'" class="rounded-full">
          <Link2 aria-hidden="true" />{{ t(order ? 'guestClaim.link' : 'guestClaim.title') }}
        </Button>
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
