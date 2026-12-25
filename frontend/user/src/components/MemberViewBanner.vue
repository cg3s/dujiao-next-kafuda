<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { Eye, LogOut } from 'lucide-vue-next'
import {
  currentUserToken, endMemberView, memberViewDeadline, memberViewState, viewedMember,
} from '../utils/memberView'

const { t } = useI18n()
const message = computed(() => {
  switch (memberViewState.value) {
    case 'closed': return t('adminUserView.closed')
    case 'forbidden': return t('adminUserView.forbidden')
    case 'expired': return t('memberView.expired')
    default: return t('memberView.failed')
  }
})
const seconds = ref(0)
const countdown = computed(() => [Math.floor(seconds.value / 60), seconds.value % 60]
  .map(n => String(n).padStart(2, '0')).join(':'))
const checkSession = () => {
  if (currentUserToken()) seconds.value = Math.ceil((memberViewDeadline() - Date.now()) / 1000)
}
const onStorage = (event: StorageEvent) => {
  if (!event.key || event.key === 'admin_token') endMemberView('expired')
}

watchEffect((cleanup) => {
  if (memberViewState.value !== 'active') return
  checkSession()
  const timer = window.setInterval(checkSession, 1000)
  window.addEventListener('pageshow', checkSession)
  window.addEventListener('storage', onStorage)
  document.addEventListener('visibilitychange', checkSession)
  cleanup(() => {
    window.clearInterval(timer)
    window.removeEventListener('pageshow', checkSession)
    window.removeEventListener('storage', onStorage)
    document.removeEventListener('visibilitychange', checkSession)
  })
})
</script>

<template>
  <aside
    v-if="memberViewState === 'active' && viewedMember"
    class="sticky top-0 z-[11000] flex h-[var(--member-view-height)] shrink-0 items-center justify-center gap-2 bg-emerald-950 px-3 text-xs text-white sm:gap-4 sm:text-sm"
  >
    <span class="flex shrink-0 items-center gap-1.5 font-semibold text-emerald-100">
      <Eye class="hidden size-4 sm:block" aria-hidden="true" />{{ t('memberView.title') }}
    </span>
    <span class="min-w-0 truncate font-medium">
      #{{ viewedMember.id }} {{ viewedMember.nickname || viewedMember.email }}
    </span>
    <span class="shrink-0 font-mono tabular-nums text-amber-200" role="timer">
      <span class="sr-only sm:not-sr-only">{{ t('memberView.remaining') }} </span>{{ countdown }}
    </span>
    <button
      type="button"
      class="flex h-8 shrink-0 items-center gap-1.5 rounded-full bg-white px-3 font-semibold text-emerald-950 hover:bg-emerald-100"
      @click="endMemberView()"
    >
      <LogOut class="hidden size-3.5 sm:block" aria-hidden="true" />{{ t('adminUserView.exit') }}
    </button>
  </aside>
  <main v-else class="grid flex-1 place-content-center gap-3 p-6 text-center" role="status">
    <Eye class="mx-auto size-6 text-muted-foreground" aria-hidden="true" />
    <h1 class="text-xl font-semibold">{{ t('memberView.title') }}</h1>
    <p class="text-sm text-muted-foreground">{{ message }}</p>
  </main>
</template>
