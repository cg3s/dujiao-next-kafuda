<template>
  <div
    v-if="visible"
    ref="support"
    :class="inline ? 'relative pointer-events-auto' : 'fixed bottom-5 right-4 z-40 sm:bottom-6 sm:right-6'"
    @keydown.esc="open = false"
  >
    <!-- Popover Card -->
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0 translate-y-2 scale-95"
      enter-to-class="opacity-100 translate-y-0 scale-100"
      leave-active-class="transition duration-120 ease-in"
      leave-from-class="opacity-100 translate-y-0 scale-100"
      leave-to-class="opacity-0 translate-y-2 scale-95"
    >
      <div
        v-if="open"
        class="absolute bottom-full right-0 z-10 mb-3 max-h-[calc(100dvh-10rem-env(safe-area-inset-bottom,0px))] w-72 max-w-[calc(100vw-2rem)] overflow-y-auto overscroll-contain rounded-2xl border bg-card p-4 text-card-foreground shadow-[var(--au-shadow-float)]"
        role="dialog"
        :aria-label="pillLabel"
      >
        <div class="flex items-center justify-between gap-2 pb-3 border-b border-border">
          <div class="flex items-center gap-2 text-sm font-semibold text-foreground">
            <Headphones class="h-4 w-4 text-primary" />
            <span>{{ pillLabel }}</span>
          </div>
          <button
            type="button"
            class="rounded-full p-1 text-muted-foreground hover:bg-secondary hover:text-foreground"
            :aria-label="t('common.close')"
            @click="open = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="mt-3 space-y-3">
          <div v-if="qrImageUrl" class="flex justify-center rounded-xl border border-border bg-white p-2.5">
            <img :src="qrImageUrl" :alt="pillLabel" class="h-40 w-40 object-contain" />
          </div>

          <div v-if="accountValue" class="rounded-xl border border-border bg-secondary/50 p-2.5">
            <div class="text-[11px] text-muted-foreground">{{ accountLabel }}</div>
            <div class="mt-1 flex items-center justify-between gap-2">
              <span class="truncate font-mono text-xs font-semibold text-foreground">{{ accountValue }}</span>
              <button
                type="button"
                class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-border bg-card px-2 py-1 text-[11px] font-medium text-foreground hover:border-primary/40 hover:text-primary"
                @click="copyAccount"
              >
                <Check v-if="copied" class="h-3 w-3 text-emerald-600" />
                <Copy v-else class="h-3 w-3" />
                <span>{{ copied ? t('aurora.support.copied') : t('aurora.support.copy') }}</span>
              </button>
            </div>
          </div>

          <div class="flex flex-col gap-2">
            <a
              v-if="primaryActionUrl"
              :href="primaryActionUrl"
              :target="primaryActionUrl.startsWith('http') ? '_blank' : undefined"
              rel="noopener noreferrer"
              class="au-btn-gradient inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl px-3 text-xs font-semibold"
            >
              <ExternalLink class="h-3.5 w-3.5" />
              <span>{{ actionLabel }}</span>
            </a>

            <WeChatContact
              :contact="contact"
              class="inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border border-border bg-background px-2.5 text-xs font-medium text-foreground hover:border-primary/40 hover:text-primary"
            />
            <div v-if="fallbackContacts.length" class="grid grid-cols-2 gap-1.5">
              <a
                v-for="item in fallbackContacts"
                :key="item.label"
                :href="item.href"
                :target="item.external ? '_blank' : undefined"
                rel="noopener noreferrer"
                class="inline-flex h-8 items-center justify-center gap-1.5 rounded-xl border border-border bg-background px-2.5 text-xs font-medium text-foreground hover:border-primary/40 hover:text-primary"
              >
                <span>{{ item.label }}</span>
              </a>
            </div>
          </div>
        </div>
      </div>
    </Transition>

    <!-- Floating Pill Trigger -->
    <button
      type="button"
      class="au-btn-gradient ml-auto flex h-11 items-center gap-2 rounded-full px-3.5 text-xs font-semibold shadow-lg sm:px-4"
      :aria-expanded="open"
      :aria-label="pillLabel"
      @click="open = !open"
    >
      <Headphones class="h-4 w-4 shrink-0" />
      <span class="hidden sm:inline">{{ pillLabel }}</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, Headphones, X } from 'lucide-vue-next'
import WeChatContact from '@/components/WeChatContact.vue'
import { resolveWeChatContact } from '../../../utils/siteContact'
import { useAppStore } from '../../../stores/app'
import { getImageUrl } from '../../../utils/image'
import { isSafeAuroraHref, readAuroraConfig, resolveAuroraLocalized } from '../utils/auroraConfig'

withDefaults(defineProps<{ inline?: boolean }>(), {
  inline: false,
})

const { t } = useI18n()
const appStore = useAppStore()
const open = ref(false)
const copied = ref(false)
const route = useRoute()
onClickOutside(useTemplateRef('support'), () => { open.value = false })
watch(() => route.path, () => { open.value = false })

const supportCfg = computed(() => readAuroraConfig(appStore.config).floating_support)
const contact = computed(() => appStore.config?.contact || {})

const qrImageUrl = computed(() => {
  const raw = String(supportCfg.value?.qr_image_url || '').trim()
  return raw ? getImageUrl(raw) : ''
})

const accountValue = computed(() => {
  const configured = String(supportCfg.value?.account_value || '').trim()
  if (configured) return configured
  return String(contact.value?.email || '').trim()
})

const accountLabel = computed(() =>
  resolveAuroraLocalized(supportCfg.value?.account_label, appStore.locale, t('aurora.support.contactAccount')),
)

const pillLabel = computed(() =>
  resolveAuroraLocalized(supportCfg.value?.label, appStore.locale, t('aurora.support.button')),
)

const actionLabel = computed(() =>
  resolveAuroraLocalized(supportCfg.value?.action_label, appStore.locale, t('aurora.support.joinNow')),
)

const primaryActionUrl = computed(() => {
  const raw = String(supportCfg.value?.action_url || '').trim()
  if (isSafeAuroraHref(raw)) return raw
  const supportUrl = String(contact.value?.support_url || '').trim()
  if (isSafeAuroraHref(supportUrl)) return supportUrl
  return ''
})

const fallbackContacts = computed(() => {
  const list: Array<{ label: string; href: string; external: boolean }> = []
  if (contact.value?.telegram && isSafeAuroraHref(contact.value.telegram)) {
    list.push({ label: 'Telegram', href: contact.value.telegram, external: true })
  }
  if (contact.value?.whatsapp && isSafeAuroraHref(contact.value.whatsapp)) {
    list.push({ label: 'WhatsApp', href: contact.value.whatsapp, external: true })
  }
  if (contact.value?.email && !accountValue.value) {
    list.push({ label: t('footer.email'), href: `mailto:${contact.value.email}`, external: false })
  }
  return list
})

const visible = computed(() => {
  if (supportCfg.value?.enabled === false) return false
  return Boolean(qrImageUrl.value || accountValue.value || primaryActionUrl.value || fallbackContacts.value.length || resolveWeChatContact(contact.value))
})

const copyAccount = async () => {
  if (!accountValue.value) return
  try {
    await navigator.clipboard.writeText(accountValue.value)
    copied.value = true
    window.setTimeout(() => { copied.value = false }, 2000)
  } catch {
    // Ignore clipboard rejection in restricted contexts.
  }
}
</script>
