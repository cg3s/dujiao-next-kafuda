import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { userOrderAPI } from '../api/order'
import { ApiRequestError } from '../api/client'
import { useUserAuthStore } from '../stores/userAuth'
import { clearGuestOrderAuth, type GuestOrderAuth } from '../utils/guestOrderAuth'
import { canClaimGuestOrder, guestOrderClaimMode, validGuestClaimCode, validGuestOrderNo } from '../utils/guestOrderClaim'
import { currentUserToken, isMemberView } from '../utils/memberView'
import { useFormValidation } from './useFormValidation'
import { toast } from './useToast'

export interface GuestClaimProps {
  order?: { order_no: string; status: string; paid_at?: string | null }
  guestAuth?: GuestOrderAuth
}

export function useGuestOrderClaim(props: GuestClaimProps) {
  const { t } = useI18n()
  const router = useRouter()
  const route = useRoute()
  const auth = useUserAuthStore()
  const emailError = useFormValidation(['email']).emailRule()
  const open = ref(false)
  const sending = ref(false)
  const submitting = ref(false)
  const busy = computed(() => sending.value || submitting.value)
  const error = ref('')
  const manualOrderNo = ref('')
  const manualEmail = ref('')
  const manualPassword = ref('')
  const code = ref('')
  const sent = ref(false)
  const cooldown = ref(0)
  const number = computed(() => props.order?.order_no ?? manualOrderNo.value.trim())
  const email = computed(() => (props.guestAuth?.email ?? manualEmail.value).trim().toLowerCase())
  const password = computed(() => (props.guestAuth?.order_password ?? manualPassword.value).trim())
  const visible = computed(() => props.order
    ? canClaimGuestOrder(props.order.status, props.order.paid_at) && validGuestOrderNo(number.value) && !!props.guestAuth
    : auth.isAuthenticated)
  const mode = computed(() => guestOrderClaimMode(auth.user, email.value))
  const returnQuery = computed(() => ({ redirect: '/guest/orders/' + number.value }))
  const emailValid = computed(() => !!email.value && !emailError(email.value))
  const needsCode = computed(() => mode.value === 'code' && emailValid.value)
  const ready = computed(() => visible.value && auth.isAuthenticated && mode.value !== 'unverified'
    && validGuestOrderNo(number.value) && emailValid.value && !!password.value)
  const canSend = computed(() => ready.value && mode.value === 'code' && !cooldown.value)
  const canSubmit = computed(() => ready.value && (mode.value === 'same' || validGuestClaimCode(code.value)))

  function setOpen(value: boolean) {
    if (busy.value) return
    open.value = value
    manualOrderNo.value = ''
    manualEmail.value = value ? auth.user?.email || '' : ''
    manualPassword.value = ''
    code.value = ''
    sent.value = false
    error.value = ''
  }

  watch([number, email, password, mode], () => {
    code.value = ''
    sent.value = false
    error.value = ''
  }, { flush: 'sync' })
  watch(cooldown, (seconds, _, cleanup) => {
    if (seconds <= 0) return
    const timer = setTimeout(() => { cooldown.value-- }, 1000)
    cleanup(() => clearTimeout(timer))
  })
  watch(() => auth.token, () => setOpen(false))
  let disposed = false
  onUnmounted(() => { disposed = true })

  async function request(action: 'code' | 'claim') {
    if (busy.value || !open.value || !(action === 'code' ? canSend.value : canSubmit.value)) return
    if (isMemberView()) {
      toast.info(t('memberView.readOnlyAction'))
      return
    }
    const token = auth.token
    if (token !== currentUserToken()) {
      error.value = t('guestClaim.sessionChanged')
      return
    }
    const orderNo = number.value
    const path = route.path
    const credentials = { email: email.value, order_password: password.value }
    const pending = action === 'code' ? sending : submitting
    pending.value = true
    error.value = ''
    try {
      if (action === 'code') {
        const result = await userOrderAPI.sendGuestClaimCode(orderNo, credentials, token)
        if (disposed || route.path !== path || auth.token !== token || token !== currentUserToken()) return
        const retryAfter = Number(result.data.data?.retry_after)
        cooldown.value = Number.isSafeInteger(retryAfter) && retryAfter >= 0 ? retryAfter : 60
        code.value = ''
        sent.value = true
        return
      }
      const result = await userOrderAPI.claimGuest(orderNo, credentials, token, mode.value === 'code' ? code.value : undefined)
      if (result.data.data?.order_no !== orderNo) {
        error.value = t('guestClaim.failed')
        return
      }
    } catch (err) {
      if (err instanceof ApiRequestError && err.kind === 'business') error.value = err.message
      else if (err instanceof ApiRequestError && err.status === 429) error.value = t('guestClaim.tryLater')
      else error.value = t(action === 'code' ? 'auth.register.errors.sendCodeFailed' : 'guestClaim.failed')
      return
    } finally {
      pending.value = false
      if (auth.token !== token) setOpen(false)
    }
    if (disposed || route.path !== path) return
    if (auth.token !== token || currentUserToken() !== token) {
      error.value = t('guestClaim.sessionChanged')
      return
    }
    if (props.guestAuth) clearGuestOrderAuth()
    setOpen(false)
    toast.success(t('guestClaim.success'))
    await router.replace({ name: 'order-detail', params: { order_no: orderNo } })
  }

  return {
    auth, visible, open, setOpen, returnQuery, number, email, mode, manualOrderNo, manualEmail, manualPassword,
    code, needsCode, sent, cooldown, canSend, canSubmit, sending, submitting, busy, error, request,
  }
}
