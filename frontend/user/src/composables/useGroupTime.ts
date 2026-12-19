import { onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { timeLeft } from '@/utils/groupBuy'
import { useAppStore } from '@/stores/app'

export function useGroupTime() {
  const app = useAppStore()
  const now = ref(app.getServerTime())
  const { locale } = useI18n()
  const timer = setInterval(() => { now.value = app.getServerTime() }, 1000)
  onUnmounted(() => clearInterval(timer))
  const deadline = (value: string) => new Date(value).toLocaleString(locale.value, {
    month: 'short', day: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit', timeZoneName: 'short',
  })
  return { now, deadline, countdown: (value: string) => timeLeft(value, now.value) }
}
