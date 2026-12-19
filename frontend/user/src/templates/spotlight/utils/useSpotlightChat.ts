import { nextTick, ref, watch, type Ref } from 'vue'
import { isMemberView } from '../../../utils/memberView.ts'

interface TidioChatApi {
  open(): void | Promise<void>
}

// The drawer stylesheet masks the launcher independently of SDK readiness.
// Never call hide/show here: they can override the site's own visibility rules.
function getChat() {
  if (isMemberView()) return
  try {
    const api = (window as Window & { tidioChatApi?: TidioChatApi }).tidioChatApi
    if (typeof api?.open !== 'function') return
    // Computed visibility includes our own menu mask, so inspect explicit widget
    // settings only. An offline agent or a missing status is not a disabled chat.
    for (const id of ['tidio-chat', 'tidio-chat-iframe', 'tidio']) {
      const widget = document.getElementById(id)
      if (widget?.hidden || widget?.style.display === 'none' || widget?.style.visibility === 'hidden') return
    }
    return api
  } catch {
    return
  }
}

export function useSpotlightChat(drawerOpen: Ref<boolean>) {
  const chatAvailable = ref(false)
  let failed: TidioChatApi | undefined

  watch(drawerOpen, (open, _, onCleanup) => {
    if (!open || typeof window === 'undefined') return
    const refresh = () => {
      const api = getChat()
      chatAvailable.value = !!api && api !== failed
    }
    const ready = () => {
      failed = undefined
      refresh()
    }

    // A site script can insert its widget after the menu opens. Observe direct
    // body children only, and release both listeners when closing or unmounting.
    const observer = new MutationObserver(refresh)
    observer.observe(document.body, { childList: true })
    document.addEventListener('tidioChat-ready', ready)
    refresh()
    onCleanup(() => {
      observer.disconnect()
      document.removeEventListener('tidioChat-ready', ready)
      chatAvailable.value = false
    })
  }, { immediate: true, flush: 'sync' })

  const openChat = async () => {
    if (!drawerOpen.value || !chatAvailable.value) return
    const api = getChat()
    if (!api) {
      chatAvailable.value = false
      return
    }
    drawerOpen.value = false
    // Reka sets data-state="closed" on the next render, releasing the CSS mask.
    await nextTick()
    if (drawerOpen.value || getChat() !== api) return
    try {
      await api.open()
    } catch {
      failed = api
    }
  }

  return { chatAvailable, openChat }
}
