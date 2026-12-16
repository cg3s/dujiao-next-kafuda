import { computed, shallowRef, watch, type Ref } from 'vue'

interface TidioChatApi {
  hide(): void
  show(): void
  open(): void
  getStatus?(): string | null
}

// Tidio is an optional site script and may load before or after the menu opens.
export function useSpotlightChat(drawerOpen: Ref<boolean>) {
  const hiddenChat = shallowRef<TidioChatApi>()

  watch(drawerOpen, (open, _, onCleanup) => {
    if (!open || typeof window === 'undefined') return
    const host = window as Window & { tidioChatApi?: TidioChatApi }
    const hideWidget = () => {
      const api = host.tidioChatApi
      if (!api || hiddenChat.value === api || typeof api.open !== 'function' ||
          typeof api.hide !== 'function' || typeof api.show !== 'function') return
      try {
        if (api.getStatus?.() === null) return
        // Respect an existing visibility rule set by the site owner.
        const widget = document.getElementById('tidio-chat-iframe') ?? document.getElementById('tidio-chat')
        if (widget?.checkVisibility?.({ visibilityProperty: true }) === false) return
        api.hide()
        hiddenChat.value = api
      } catch {
        // A failed third-party script must not prevent the menu from opening.
      }
    }

    document.addEventListener('tidioChat-ready', hideWidget)
    hideWidget()
    onCleanup(() => {
      document.removeEventListener('tidioChat-ready', hideWidget)
      const api = hiddenChat.value
      hiddenChat.value = undefined
      if (!api || host.tidioChatApi !== api) return
      try {
        api.show()
      } catch {
        // The widget can be unloaded independently of the storefront.
      }
    })
  }, { immediate: true, flush: 'sync' })

  const openChat = () => {
    const api = hiddenChat.value
    if (!api) return
    // Synchronous watch cleanup restores the widget before opening its conversation.
    drawerOpen.value = false
    try {
      api.open()
    } catch {
      // If opening fails, the visitor can still use the restored launcher.
    }
  }

  return { chatAvailable: computed(() => !!hiddenChat.value), openChat }
}
