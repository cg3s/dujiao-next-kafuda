<template>
  <span
    class="inline-flex shrink-0 items-center justify-center overflow-hidden rounded-lg border select-none"
    :class="[sizeClass, containerClass]"
    :title="serviceName || serviceCode"
    aria-hidden="true"
  >
    <!-- OpenAI / ChatGPT (official 6-petal monochrome vector) -->
    <svg
      v-if="meta.brand === 'openai'"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      :class="svgClass"
    >
      <g stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round">
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" />
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" transform="rotate(60 12 12)" />
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" transform="rotate(120 12 12)" />
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" transform="rotate(180 12 12)" />
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" transform="rotate(240 12 12)" />
        <path d="M 14.143 13.237 L 14.143 5.806 A 3.337 3.337 0 1 0 7.708 7.047" transform="rotate(300 12 12)" />
      </g>
    </svg>

    <!-- Google / Gmail -->
    <svg v-else-if="meta.brand === 'google'" viewBox="0 0 24 24" :class="svgClass">
      <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z" />
      <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" />
      <path fill="#FBBC05" d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" />
      <path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" />
    </svg>

    <!-- YouTube -->
    <svg v-else-if="meta.brand === 'youtube'" viewBox="0 0 24 24" :class="svgClass">
      <rect x="2" y="5" width="20" height="14" rx="4" fill="#FF0000" />
      <polygon points="10,8.8 16,12 10,15.2" fill="#FFFFFF" />
    </svg>

    <!-- Claude / Anthropic -->
    <svg v-else-if="meta.brand === 'claude'" viewBox="0 0 24 24" :class="svgClass" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
      <line x1="12" y1="3" x2="12" y2="21" />
      <line x1="3" y1="12" x2="21" y2="12" />
      <line x1="5.6" y1="5.6" x2="18.4" y2="18.4" />
      <line x1="18.4" y1="5.6" x2="5.6" y2="18.4" />
      <line x1="8.5" y1="3.8" x2="15.5" y2="20.2" stroke-width="1.4" />
      <line x1="20.2" y1="8.5" x2="3.8" y2="15.5" stroke-width="1.4" />
    </svg>

    <!-- Telegram -->
    <svg v-else-if="meta.brand === 'telegram'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M21.4 4.6a1.1 1.1 0 0 0-1.15-.16L3.1 11.4c-.77.31-.74 1.4.05 1.66l4.2 1.38 1.62 5.06c.22.69 1.12.88 1.6.34l2.33-2.64 4.46 3.28c.58.43 1.41.11 1.56-.6l2.74-14.1a1.1 1.1 0 0 0-.26-1.18Zm-3.7 3.74-7.65 6.83-.34 2.9-.98-3.05 8.97-6.68Z" />
    </svg>

    <!-- WhatsApp -->
    <svg v-else-if="meta.brand === 'whatsapp'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M12 2.5A9.4 9.4 0 0 0 3.85 16.6L2.5 21.5l5.03-1.32A9.45 9.45 0 1 0 12 2.5Zm5.3 13.1c-.22.63-1.29 1.2-1.78 1.27-.46.07-1.04.1-1.68-.1-.39-.12-.88-.29-1.52-.57-2.67-1.15-4.42-3.85-4.55-4.03-.13-.18-1.08-1.44-1.08-2.75 0-1.3.68-1.94.92-2.21.24-.26.53-.33.7-.33h.5c.16 0 .38-.06.59.45.22.53.75 1.83.82 1.96.06.13.11.29.02.46-.09.18-.13.29-.26.44-.13.16-.28.35-.4.47-.13.13-.27.27-.11.53.15.27.69 1.14 1.48 1.84 1.02.91 1.88 1.19 2.14 1.32.27.13.42.11.58-.07.15-.18.66-.77.84-1.03.17-.27.35-.22.59-.13.24.09 1.54.73 1.81.86.26.13.44.2.5.31.07.11.07.64-.15 1.26Z" />
    </svg>

    <!-- Discord -->
    <svg v-else-if="meta.brand === 'discord'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M19.27 5.33A16.9 16.9 0 0 0 15.1 4a11.7 11.7 0 0 0-.52 1.07 15.6 15.6 0 0 0-5.16 0A11.7 11.7 0 0 0 8.9 4a16.9 16.9 0 0 0-4.18 1.33C2.08 9.33 1.36 13.24 1.72 17.1a17.1 17.1 0 0 0 5.13 2.63c.41-.57.78-1.18 1.1-1.82a10.9 10.9 0 0 1-1.73-.84l.42-.33a12.1 12.1 0 0 0 10.72 0l.42.33c-.55.33-1.13.61-1.73.84.32.64.69 1.25 1.1 1.82a17.1 17.1 0 0 0 5.13-2.63c.43-4.47-.73-8.34-3.01-11.77ZM8.68 14.74c-1 0-1.82-.93-1.82-2.07 0-1.14.8-2.07 1.82-2.07 1.02 0 1.84.93 1.82 2.07 0 1.14-.8 2.07-1.82 2.07Zm6.64 0c-1 0-1.82-.93-1.82-2.07 0-1.14.8-2.07 1.82-2.07 1.02 0 1.84.93 1.82 2.07 0 1.14-.8 2.07-1.82 2.07Z" />
    </svg>

    <!-- Apple -->
    <svg v-else-if="meta.brand === 'apple'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M16.36 12.7c.02 2.13 1.87 2.84 1.89 2.85-.02.05-.3 1.01-.98 2-.59.86-1.2 1.72-2.16 1.74-.94.02-1.25-.56-2.33-.56-1.08 0-1.42.54-2.31.58-.93.04-1.64-.93-2.23-1.79-1.22-1.76-2.15-4.97-.9-7.14.62-1.08 1.73-1.76 2.93-1.78.92-.02 1.78.62 2.34.62.56 0 1.61-.77 2.71-.66.46.02 1.76.19 2.6 1.41-.07.04-1.55.9-1.56 2.73ZM14.6 6.95c.49-.6.83-1.43.74-2.26-.71.03-1.57.47-2.08 1.07-.45.52-.85 1.37-.74 2.18.8.06 1.59-.4 2.08-.99Z" />
    </svg>

    <!-- Microsoft -->
    <svg v-else-if="meta.brand === 'microsoft'" viewBox="0 0 24 24" :class="svgClass">
      <rect x="3" y="3" width="8.5" height="8.5" fill="#F25022" />
      <rect x="12.5" y="3" width="8.5" height="8.5" fill="#7FBA00" />
      <rect x="3" y="12.5" width="8.5" height="8.5" fill="#00A4EF" />
      <rect x="12.5" y="12.5" width="8.5" height="8.5" fill="#FFB900" />
    </svg>

    <!-- X / Twitter -->
    <svg v-else-if="meta.brand === 'x'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
    </svg>

    <!-- Instagram -->
    <svg v-else-if="meta.brand === 'instagram'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" :class="svgClass">
      <rect x="3" y="3" width="18" height="18" rx="5" />
      <circle cx="12" cy="12" r="4" />
      <circle cx="17.3" cy="6.7" r="1" fill="currentColor" stroke="none" />
    </svg>

    <!-- Facebook -->
    <svg v-else-if="meta.brand === 'facebook'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M14 13.5h2.5l1-4H14v-2c0-1.03 0-2 2-2h1.5V2.14c-.33-.04-1.56-.14-2.86-.14-2.72 0-4.64 1.66-4.64 4.7v2.8H7v4h3V22h4v-8.5Z" />
    </svg>

    <!-- TikTok -->
    <svg v-else-if="meta.brand === 'tiktok'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M16.6 5.82A4.28 4.28 0 0 1 15.54 3h-3.09v12.4a2.59 2.59 0 0 1-2.59 2.5 2.59 2.59 0 0 1-2.59-2.6 2.59 2.59 0 0 1 3.35-2.48V9.66a5.7 5.7 0 0 0-.76-.05A5.68 5.68 0 0 0 4.18 15.3 5.68 5.68 0 0 0 9.86 21a5.68 5.68 0 0 0 5.68-5.68V9.01a7.35 7.35 0 0 0 4.3 1.38V7.3a4.28 4.28 0 0 1-3.24-1.48Z" />
    </svg>

    <!-- Amazon -->
    <svg v-else-if="meta.brand === 'amazon'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" :class="svgClass">
      <path d="M5 14.5c3.5 3 10.5 3 14 0" />
      <path d="M16.5 13.5l2.8.8-.8 2.7" />
      <text x="12" y="12" text-anchor="middle" fill="currentColor" stroke="none" font-size="11" font-weight="800" font-family="sans-serif">a</text>
    </svg>

    <!-- PayPal -->
    <svg v-else-if="meta.brand === 'paypal'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M7.6 19.5H5.2l1.9-12h5.1c2.5 0 4.1 1.2 3.7 3.7-.4 2.7-2.4 4.1-5.1 4.1H9l-.7 4.2h-.7Zm3.9-6.6c1.4 0 2.4-.7 2.6-2 .2-1.1-.5-1.7-1.9-1.7H9.6l-.6 3.7h2.5Z" />
    </svg>

    <!-- Netflix -->
    <svg v-else-if="meta.brand === 'netflix'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M6.5 3h3.2l4.6 11.4V3h3.2v18h-3.1L9.7 9.4V21H6.5V3Z" />
    </svg>

    <!-- Spotify -->
    <svg v-else-if="meta.brand === 'spotify'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" :class="svgClass">
      <path d="M5 9.5c4.5-1.4 9.8-1 14 .9" />
      <path d="M6.2 13.2c3.8-1.1 8.1-.8 11.6.8" />
      <path d="M7.4 16.8c3-.8 6.4-.5 9.2.7" />
    </svg>

    <!-- Steam -->
    <svg v-else-if="meta.brand === 'steam'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <circle cx="15.5" cy="8.5" r="3.5" fill="none" stroke="currentColor" stroke-width="2" />
      <circle cx="15.5" cy="8.5" r="1.4" />
      <circle cx="8" cy="16" r="2.8" fill="none" stroke="currentColor" stroke-width="2" />
      <path d="M9.7 13.8 12.6 10.6" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" />
    </svg>

    <!-- WeChat -->
    <svg v-else-if="meta.brand === 'wechat'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M9.5 4.5C5.9 4.5 3 6.9 3 9.9c0 1.7.9 3.2 2.4 4.2l-.6 2.1 2.2-1.1c.8.2 1.6.4 2.5.4h.4c-.1-.5-.2-1-.2-1.5 0-2.9 2.7-5.2 6.1-5.2h.4C15.5 6.3 12.8 4.5 9.5 4.5Zm6.3 5.5c-2.9 0-5.2 1.9-5.2 4.3s2.3 4.3 5.2 4.3c.7 0 1.3-.1 1.9-.3l1.7.9-.5-1.6c1.2-.8 2.1-2 2.1-3.3 0-2.4-2.3-4.3-5.2-4.3Z" />
    </svg>

    <!-- LINE -->
    <svg v-else-if="meta.brand === 'line'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M12 4C6.9 4 3 7.3 3 11.4c0 3.7 3.2 6.7 7.6 7.3.3.1.7.2.8.5l-.2 1.7c0 .2.2.4.4.3 2.5-1.3 6.2-3.9 7.8-6.4 1-1.3 1.6-2.4 1.6-3.4C21 7.3 17.1 4 12 4Z" />
    </svg>

    <!-- LinkedIn -->
    <svg v-else-if="meta.brand === 'linkedin'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <rect x="4.5" y="9.5" width="3.2" height="10" rx="0.5" />
      <circle cx="6.1" cy="6.1" r="1.9" />
      <path d="M10.4 9.5h3v1.4h.05c.42-.8 1.45-1.65 2.98-1.65 3.18 0 3.77 2.09 3.77 4.8v5.45h-3.15v-4.83c0-1.15-.02-2.64-1.6-2.64-1.61 0-1.85 1.25-1.85 2.55v4.92h-3.2V9.5Z" />
    </svg>

    <!-- Snapchat -->
    <svg v-else-if="meta.brand === 'snapchat'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round" :class="svgClass">
      <path d="M12 4c-2.6 0-4.4 1.9-4.4 4.6v2.1c-.5-.1-1.1.1-1.2.6-.1.5.3.9 1 1.2-.2 1.7-1.4 2.9-3 3.4-.3.1-.3.5 0 .7 1 .5 2.1.6 2.9.9.2.6.5 1 1.1 1 .8 0 1.6-.4 3.6-.4s2.8.4 3.6.4c.6 0 .9-.4 1.1-1 .8-.3 1.9-.4 2.9-.9.3-.2.3-.6 0-.7-1.6-.5-2.8-1.7-3-3.4.7-.3 1.1-.7 1-1.2-.1-.5-.7-.7-1.2-.6V8.6C16.4 5.9 14.6 4 12 4Z" />
    </svg>

    <!-- GitHub -->
    <svg v-else-if="meta.brand === 'github'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M12 2.5a9.5 9.5 0 0 0-3 18.5c.47.09.64-.2.64-.46v-1.6c-2.62.57-3.17-1.26-3.17-1.26-.43-1.08-1.05-1.37-1.05-1.37-.85-.59.07-.58.07-.58.95.07 1.45.97 1.45.97.84 1.44 2.2 1.02 2.74.78.08-.61.33-1.02.6-1.26-2.09-.24-4.29-1.05-4.29-4.66 0-1.03.37-1.87.97-2.53-.1-.24-.42-1.2.09-2.5 0 0 .79-.25 2.6.97a9 9 0 0 1 4.74 0c1.8-1.22 2.6-.97 2.6-.97.51 1.3.19 2.26.09 2.5.6.66.97 1.5.97 2.53 0 3.62-2.2 4.42-4.3 4.65.34.29.64.87.64 1.76v2.6c0 .26.17.55.65.46A9.5 9.5 0 0 0 12 2.5Z" />
    </svg>

    <!-- Uber -->
    <svg v-else-if="meta.brand === 'uber'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <text x="12" y="15.5" text-anchor="middle" font-size="9.5" font-weight="800" font-family="sans-serif">Uber</text>
    </svg>

    <!-- Binance -->
    <svg v-else-if="meta.brand === 'binance'" viewBox="0 0 24 24" fill="currentColor" :class="svgClass">
      <path d="M12 3.5 15.2 6.7 13.4 8.5 12 7.1 10.6 8.5 8.8 6.7 12 3.5Zm0 5.9 2.6 2.6L12 14.6 9.4 12 12 9.4Zm-5.9.8L7.9 12 6.1 13.8 4.3 12l1.8-1.8Zm11.8 0L19.7 12l-1.8 1.8L16.1 12l1.8-1.8ZM12 16.9l1.4-1.4 1.8 1.8L12 20.5l-3.2-3.2 1.8-1.8 1.4 1.4Z" />
    </svg>

    <!-- Coinbase -->
    <svg v-else-if="meta.brand === 'coinbase'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round" :class="svgClass">
      <path d="M16.5 8.2a6 6 0 1 0 0 7.6" />
    </svg>

    <!-- Deterministic styled monogram fallback -->
    <span v-else class="font-bold leading-none tracking-tight" :class="monogramClass">
      {{ meta.monogram }}
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { resolveSmsServiceIcon } from '../../utils/smsIcons'

const props = withDefaults(defineProps<{
  serviceName?: string
  serviceCode?: string
  featuredKey?: string
  size?: 'xs' | 'sm' | 'md'
}>(), {
  size: 'md',
})

const meta = computed(() =>
  resolveSmsServiceIcon(props.serviceName, props.serviceCode, props.featuredKey),
)

const sizeClass = computed(() => {
  if (props.size === 'xs') return 'h-5 w-5 rounded-md'
  if (props.size === 'sm') return 'h-6 w-6 rounded-md'
  return 'h-8 w-8 rounded-lg'
})

const svgClass = computed(() => {
  if (props.size === 'xs') return 'h-3.5 w-3.5'
  if (props.size === 'sm') return 'h-4 w-4'
  return 'h-4.5 w-4.5'
})

const monogramClass = computed(() => {
  if (props.size === 'xs') return 'text-[9px]'
  if (props.size === 'sm') return 'text-[10px]'
  return 'text-[11px]'
})

const containerClass = computed(() => {
  switch (meta.value.brand) {
    case 'openai':
      return 'border-zinc-300 bg-zinc-950 text-white dark:border-zinc-700 dark:bg-white dark:text-zinc-950'
    case 'google':
      return 'border-zinc-200 bg-white dark:border-zinc-700 dark:bg-zinc-100'
    case 'youtube':
      return 'border-red-500/25 bg-red-500/10'
    case 'claude':
      return 'border-[#D97757]/30 bg-[#D97757]/12 text-[#C86443] dark:text-[#E58A6A]'
    case 'telegram':
      return 'border-[#26A5E4]/30 bg-[#26A5E4]/12 text-[#229ED9]'
    case 'whatsapp':
      return 'border-[#25D366]/30 bg-[#25D366]/12 text-[#1FB858]'
    case 'discord':
      return 'border-[#5865F2]/30 bg-[#5865F2]/12 text-[#5865F2]'
    case 'apple':
      return 'border-zinc-300 bg-zinc-100 text-zinc-900 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-100'
    case 'microsoft':
      return 'border-zinc-200 bg-white dark:border-zinc-700 dark:bg-zinc-900'
    case 'x':
    case 'uber':
      return 'border-zinc-300 bg-zinc-950 text-white dark:border-zinc-700 dark:bg-zinc-900 dark:text-white'
    case 'instagram':
      return 'border-pink-500/30 bg-gradient-to-br from-amber-500/15 via-pink-500/15 to-violet-500/15 text-pink-600 dark:text-pink-400'
    case 'facebook':
      return 'border-[#1877F2]/30 bg-[#1877F2]/12 text-[#1877F2]'
    case 'tiktok':
      return 'border-zinc-300 bg-zinc-950 text-white dark:border-zinc-700 dark:bg-zinc-900 dark:text-cyan-300'
    case 'amazon':
      return 'border-amber-500/30 bg-amber-500/12 text-amber-700 dark:text-amber-400'
    case 'paypal':
      return 'border-[#00457C]/30 bg-[#0079C1]/12 text-[#005EA6] dark:text-[#4BA3E3]'
    case 'netflix':
      return 'border-red-600/30 bg-red-600/12 text-red-600'
    case 'spotify':
      return 'border-[#1DB954]/30 bg-[#1DB954]/12 text-[#1DB954]'
    case 'steam':
      return 'border-slate-500/30 bg-slate-900 text-slate-100 dark:border-slate-600'
    case 'wechat':
      return 'border-[#07C160]/30 bg-[#07C160]/12 text-[#07C160]'
    case 'line':
      return 'border-[#06C755]/30 bg-[#06C755]/12 text-[#06C755]'
    case 'linkedin':
      return 'border-[#0A66C2]/30 bg-[#0A66C2]/12 text-[#0A66C2]'
    case 'snapchat':
      return 'border-yellow-500/40 bg-yellow-400/20 text-zinc-900 dark:text-yellow-300'
    case 'github':
      return 'border-zinc-300 bg-zinc-900 text-white dark:border-zinc-700 dark:bg-zinc-800'
    case 'binance':
      return 'border-[#F0B90B]/35 bg-[#F0B90B]/15 text-[#C99A00] dark:text-[#F0B90B]'
    case 'coinbase':
      return 'border-[#0052FF]/30 bg-[#0052FF]/12 text-[#0052FF]'
    default:
      return `${meta.value.bgClass} ${meta.value.textClass}`
  }
})
</script>
