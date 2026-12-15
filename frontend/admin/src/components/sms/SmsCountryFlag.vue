<template>
  <span
    class="inline-flex shrink-0 items-center justify-center overflow-hidden rounded-[3px] border border-black/15 dark:border-white/15 shadow-[0_0_0_0.5px_rgba(0,0,0,0.04)] select-none"
    :class="sizeClass"
    :title="countryName || countryCode"
    :data-country-iso="resolved.iso2 || undefined"
    aria-hidden="true"
  >
    <svg
      v-if="spec.kind !== 'fallback'"
      viewBox="0 0 24 18"
      class="h-full w-full block"
      preserveAspectRatio="none"
    >
      <!-- 2-band horizontal -->
      <template v-if="spec.kind === 'h2'">
        <rect x="0" y="0" width="24" height="9" :fill="spec.colors[0]" />
        <rect x="0" y="9" width="24" height="9" :fill="spec.colors[1]" />
      </template>

      <!-- 3-band horizontal -->
      <template v-else-if="spec.kind === 'h3'">
        <template v-if="spec.emblem === 'band-wide'">
          <rect x="0" y="0" width="24" height="4.5" :fill="spec.colors[0]" />
          <rect x="0" y="4.5" width="24" height="9" :fill="spec.colors[1]" />
          <rect x="0" y="13.5" width="24" height="4.5" :fill="spec.colors[2]" />
        </template>
        <template v-else>
          <rect x="0" y="0" width="24" height="6" :fill="spec.colors[0]" />
          <rect x="0" y="6" width="24" height="6" :fill="spec.colors[1]" />
          <rect x="0" y="12" width="24" height="6" :fill="spec.colors[2]" />
        </template>
        <circle v-if="spec.emblem === 'sun'" cx="12" cy="9" r="2" fill="#F6B40E" />
        <circle v-else-if="spec.emblem === 'wheel'" cx="12" cy="9" r="2.1" fill="none" stroke="#000080" stroke-width="0.8" />
        <polygon v-else-if="spec.emblem === 'star-gold'" points="12,6.2 12.8,8.3 15,8.3 13.2,9.6 13.9,11.7 12,10.4 10.1,11.7 10.8,9.6 9,8.3 11.2,8.3" fill="#FFFFFF" />
        <polygon v-else-if="spec.emblem === 'star-red'" points="12,6.4 12.7,8.3 14.7,8.3 13.1,9.5 13.7,11.4 12,10.2 10.3,11.4 10.9,9.5 9.3,8.3 11.3,8.3" fill="#111111" />
      </template>

      <!-- 3-band vertical -->
      <template v-else-if="spec.kind === 'v3'">
        <rect x="0" y="0" width="8" height="18" :fill="spec.colors[0]" />
        <rect x="8" y="0" width="8" height="18" :fill="spec.colors[1]" />
        <rect x="16" y="0" width="8" height="18" :fill="spec.colors[2]" />
        <path v-if="spec.emblem === 'maple'" d="M12 4.8 12.8 7l1.8-.5-.7 1.7 1.4 1-1.9.7.3 1.4-1.3-.3v2.2h-.8V11l-1.3.3.3-1.4-1.9-.7 1.4-1-.7-1.7 1.8.5Z" fill="#D80621" />
        <polygon v-else-if="spec.emblem === 'star-gold'" points="12,6.5 12.7,8.4 14.6,8.4 13,9.6 13.6,11.5 12,10.3 10.4,11.5 11,9.6 9.4,8.4 11.3,8.4" fill="#FCD116" />
        <circle v-else-if="spec.emblem === 'dot-brown'" cx="12" cy="9" r="1.8" fill="#8C5A2B" />
      </template>

      <!-- 2-band vertical split -->
      <template v-else-if="spec.kind === 'v2-left'">
        <rect x="0" y="0" :width="24 * spec.leftRatio" height="18" :fill="spec.colors[0]" />
        <rect :x="24 * spec.leftRatio" y="0" :width="24 * (1 - spec.leftRatio)" height="18" :fill="spec.colors[1]" />
        <g v-if="spec.emblem === 'crescent-white'">
          <circle cx="14.6" cy="9" r="3.6" fill="#FFFFFF" />
          <circle cx="15.8" cy="8.2" r="3" fill="#01411C" />
          <circle cx="16.4" cy="7.5" r="0.9" fill="#FFFFFF" />
        </g>
        <g v-else-if="spec.emblem === 'crescent-red'">
          <circle cx="12" cy="9" r="3.4" fill="#D21034" />
          <circle cx="13.2" cy="9" r="2.7" fill="#FFFFFF" />
          <circle cx="13.7" cy="9" r="0.85" fill="#D21034" />
        </g>
        <circle v-else-if="spec.emblem === 'dot-gold'" :cx="24 * spec.leftRatio" cy="9" r="2.6" fill="#FFCC00" />
      </template>

      <!-- Cross / Nordic flags -->
      <template v-else-if="spec.kind === 'cross'">
        <rect x="0" y="0" width="24" height="18" :fill="spec.bg" />
        <template v-if="spec.centered">
          <rect x="10.2" y="3.5" width="3.6" height="11" :fill="spec.cross" />
          <rect x="6.5" y="7.2" width="11" height="3.6" :fill="spec.cross" />
        </template>
        <template v-else>
          <rect x="7" y="0" width="3.8" height="18" :fill="spec.cross" />
          <rect x="0" y="7.1" width="24" height="3.8" :fill="spec.cross" />
          <template v-if="spec.inner">
            <rect x="8" y="0" width="1.8" height="18" :fill="spec.inner" />
            <rect x="0" y="8.1" width="24" height="1.8" :fill="spec.inner" />
          </template>
        </template>
      </template>

      <!-- Centered disc -->
      <template v-else-if="spec.kind === 'disc'">
        <rect x="0" y="0" width="24" height="18" :fill="spec.bg" />
        <circle :cx="12 + (spec.offsetX || 0)" cy="9" r="4.5" :fill="spec.disc" />
      </template>

      <!-- Centered star -->
      <template v-else-if="spec.kind === 'star'">
        <rect x="0" y="0" width="24" height="18" :fill="spec.bg" />
        <polygon points="12,4.4 13.3,8.1 17.2,8.1 14,10.3 15.2,14 12,11.8 8.8,14 10,10.3 6.8,8.1 10.7,8.1" :fill="spec.star" />
      </template>

      <!-- Crescent & star -->
      <template v-else-if="spec.kind === 'crescent'">
        <rect x="0" y="0" width="24" height="18" :fill="spec.bg" />
        <circle v-if="spec.disc" cx="12" cy="9" r="5" :fill="spec.disc" />
        <circle :cx="spec.disc ? 11.4 : 10.5" cy="9" :r="spec.disc ? 3.2 : 4" :fill="spec.fg" />
        <circle :cx="spec.disc ? 12.4 : 11.8" cy="9" :r="spec.disc ? 2.5 : 3.2" :fill="spec.disc || spec.bg" />
        <circle :cx="spec.disc ? 13.2 : 14.8" cy="9" :r="spec.disc ? 0.9 : 1.1" :fill="spec.fg" />
      </template>

      <!-- Canton + stripes (US, Malaysia, Greece, Liberia) -->
      <template v-else-if="spec.kind === 'canton-stripes'">
        <rect x="0" y="0" width="24" height="18" :fill="spec.stripeB" />
        <rect x="0" y="0" width="24" height="2" :fill="spec.stripeA" />
        <rect x="0" y="4" width="24" height="2" :fill="spec.stripeA" />
        <rect x="0" y="8" width="24" height="2" :fill="spec.stripeA" />
        <rect x="0" y="12" width="24" height="2" :fill="spec.stripeA" />
        <rect x="0" y="16" width="24" height="2" :fill="spec.stripeA" />
        <rect x="0" y="0" width="11" height="10" :fill="spec.canton" />
        <template v-if="spec.emblem === 'us'">
          <g fill="#FFFFFF">
            <circle cx="2.2" cy="2" r="0.65" /><circle cx="4.8" cy="2" r="0.65" /><circle cx="7.4" cy="2" r="0.65" /><circle cx="9.6" cy="2" r="0.65" />
            <circle cx="3.5" cy="4" r="0.65" /><circle cx="6.1" cy="4" r="0.65" /><circle cx="8.7" cy="4" r="0.65" />
            <circle cx="2.2" cy="6" r="0.65" /><circle cx="4.8" cy="6" r="0.65" /><circle cx="7.4" cy="6" r="0.65" /><circle cx="9.6" cy="6" r="0.65" />
            <circle cx="3.5" cy="8" r="0.65" /><circle cx="6.1" cy="8" r="0.65" /><circle cx="8.7" cy="8" r="0.65" />
          </g>
        </template>
        <template v-else-if="spec.emblem === 'my'">
          <circle cx="4.8" cy="5" r="2.7" fill="#FFCC00" />
          <circle cx="5.8" cy="5" r="2.2" fill="#010066" />
          <circle cx="7.9" cy="5" r="1.2" fill="#FFCC00" />
        </template>
        <template v-else-if="spec.emblem === 'gr'">
          <rect x="4.5" y="0" width="2" height="10" fill="#FFFFFF" />
          <rect x="0" y="4" width="11" height="2" fill="#FFFFFF" />
        </template>
        <template v-else>
          <polygon points="5.5,2.2 6.2,4.3 8.4,4.3 6.6,5.6 7.3,7.7 5.5,6.4 3.7,7.7 4.4,5.6 2.6,4.3 4.8,4.3" fill="#FFFFFF" />
        </template>
      </template>

      <!-- Hoist triangle + 2 horizontal bands (Czechia, Philippines) -->
      <template v-else-if="spec.kind === 'hoist-tri'">
        <rect x="0" y="0" width="24" height="9" :fill="spec.top" />
        <rect x="0" y="9" width="24" height="9" :fill="spec.bot" />
        <polygon points="0,0 11,9 0,18" :fill="spec.tri" />
        <circle v-if="spec.star" cx="3.8" cy="9" r="1.8" :fill="spec.star" />
      </template>

      <!-- Pan-Arab hoist + 3 stripes -->
      <template v-else-if="spec.kind === 'arab'">
        <rect x="0" y="0" width="24" height="6" :fill="spec.colors[0]" />
        <rect x="0" y="6" width="24" height="6" :fill="spec.colors[1]" />
        <rect x="0" y="12" width="24" height="6" :fill="spec.colors[2]" />
        <polygon v-if="spec.triangle" points="0,0 10,9 0,18" :fill="spec.hoist" />
        <rect v-else x="0" y="0" width="6.5" height="18" :fill="spec.hoist" />
      </template>

      <!-- Special iconic flags -->
      <template v-else-if="spec.kind === 'special'">
        <!-- United Kingdom -->
        <template v-if="spec.id === 'gb'">
          <rect x="0" y="0" width="24" height="18" fill="#012169" />
          <path d="M0,0 L24,18 M24,0 L0,18" stroke="#FFFFFF" stroke-width="3.6" />
          <path d="M0,0 L24,18 M24,0 L0,18" stroke="#C8102E" stroke-width="1.6" />
          <path d="M12,0 V18 M0,9 H24" stroke="#FFFFFF" stroke-width="5" />
          <path d="M12,0 V18 M0,9 H24" stroke="#C8102E" stroke-width="2.8" />
        </template>
        <!-- Brazil -->
        <template v-else-if="spec.id === 'br'">
          <rect x="0" y="0" width="24" height="18" fill="#009C3B" />
          <polygon points="12,2.2 21.5,9 12,15.8 2.5,9" fill="#FFDF00" />
          <circle cx="12" cy="9" r="3.9" fill="#002776" />
          <path d="M8.4,8.2 Q12,6.9 15.6,9.4" fill="none" stroke="#FFFFFF" stroke-width="0.9" />
        </template>
        <!-- South Korea -->
        <template v-else-if="spec.id === 'kr'">
          <rect x="0" y="0" width="24" height="18" fill="#FFFFFF" />
          <circle cx="12" cy="9" r="4.2" fill="#CD2E3A" />
          <path d="M7.8,9 A4.2,4.2 0 0,0 16.2,9 A2.1,2.1 0 0,1 12,9 A2.1,2.1 0 0,0 7.8,9 Z" fill="#0047A0" />
          <g stroke="#111111" stroke-width="1">
            <line x1="3.5" y1="5.2" x2="6" y2="2.7" />
            <line x1="18" y1="2.7" x2="20.5" y2="5.2" />
            <line x1="3.5" y1="12.8" x2="6" y2="15.3" />
            <line x1="18" y1="15.3" x2="20.5" y2="12.8" />
          </g>
        </template>
        <!-- China -->
        <template v-else-if="spec.id === 'cn'">
          <rect x="0" y="0" width="24" height="18" fill="#DE2910" />
          <polygon points="5.2,2.8 5.9,4.9 8.1,4.9 6.3,6.2 7,8.3 5.2,7 3.4,8.3 4.1,6.2 2.3,4.9 4.5,4.9" fill="#FFDE00" />
          <g fill="#FFDE00">
            <circle cx="9.8" cy="2.6" r="0.7" />
            <circle cx="11.2" cy="4.4" r="0.7" />
            <circle cx="11.2" cy="6.8" r="0.7" />
            <circle cx="9.8" cy="8.6" r="0.7" />
          </g>
        </template>
        <!-- Hong Kong -->
        <template v-else-if="spec.id === 'hk'">
          <rect x="0" y="0" width="24" height="18" fill="#DE2910" />
          <g fill="#FFFFFF" transform="translate(12 9)">
            <ellipse cx="0" cy="-3" rx="1.4" ry="2.4" />
            <ellipse cx="0" cy="-3" rx="1.4" ry="2.4" transform="rotate(72)" />
            <ellipse cx="0" cy="-3" rx="1.4" ry="2.4" transform="rotate(144)" />
            <ellipse cx="0" cy="-3" rx="1.4" ry="2.4" transform="rotate(216)" />
            <ellipse cx="0" cy="-3" rx="1.4" ry="2.4" transform="rotate(288)" />
          </g>
        </template>
        <!-- Taiwan -->
        <template v-else-if="spec.id === 'tw'">
          <rect x="0" y="0" width="24" height="18" fill="#FE0000" />
          <rect x="0" y="0" width="12" height="9" fill="#000095" />
          <circle cx="6" cy="4.5" r="2.2" fill="#FFFFFF" />
        </template>
        <!-- Israel -->
        <template v-else-if="spec.id === 'il'">
          <rect x="0" y="0" width="24" height="18" fill="#FFFFFF" />
          <rect x="0" y="2" width="24" height="2.2" fill="#0038B8" />
          <rect x="0" y="13.8" width="24" height="2.2" fill="#0038B8" />
          <polygon points="12,5.6 14.8,10.6 9.2,10.6" fill="none" stroke="#0038B8" stroke-width="0.9" />
          <polygon points="12,12.4 14.8,7.4 9.2,7.4" fill="none" stroke="#0038B8" stroke-width="0.9" />
        </template>
        <!-- Saudi Arabia -->
        <template v-else-if="spec.id === 'sa'">
          <rect x="0" y="0" width="24" height="18" fill="#006C35" />
          <line x1="6" y1="8.2" x2="18" y2="8.2" stroke="#FFFFFF" stroke-width="1.6" stroke-linecap="round" />
          <line x1="7.5" y1="11.5" x2="16.5" y2="11.5" stroke="#FFFFFF" stroke-width="1" stroke-linecap="round" />
        </template>
        <!-- Kazakhstan -->
        <template v-else-if="spec.id === 'kz'">
          <rect x="0" y="0" width="24" height="18" fill="#00AFCA" />
          <rect x="1.5" y="1.5" width="1.5" height="15" fill="#FEC50C" />
          <circle cx="13" cy="8.5" r="3" fill="#FEC50C" />
        </template>
        <!-- Australia / New Zealand -->
        <template v-else-if="spec.id === 'au' || spec.id === 'nz'">
          <rect x="0" y="0" width="24" height="18" fill="#012169" />
          <rect x="0" y="0" width="11" height="9" fill="#012169" />
          <path d="M0,0 L11,9 M11,0 L0,9" stroke="#FFFFFF" stroke-width="1.6" />
          <path d="M5.5,0 V9 M0,4.5 H11" stroke="#FFFFFF" stroke-width="2.4" />
          <path d="M5.5,0 V9 M0,4.5 H11" stroke="#C8102E" stroke-width="1.3" />
          <g :fill="spec.id === 'nz' ? '#C8102E' : '#FFFFFF'" :stroke="spec.id === 'nz' ? '#FFFFFF' : 'none'" stroke-width="0.4">
            <circle cx="17.5" cy="4.2" r="1.1" />
            <circle cx="20.4" cy="7.5" r="1" />
            <circle cx="15.2" cy="8.6" r="1" />
            <circle cx="17.6" cy="13.6" r="1.2" />
            <circle v-if="spec.id === 'au'" cx="5.5" cy="13.5" r="1.5" />
          </g>
        </template>
        <!-- South Africa -->
        <template v-else-if="spec.id === 'za'">
          <rect x="0" y="0" width="24" height="9" fill="#E03C31" />
          <rect x="0" y="9" width="24" height="9" fill="#001489" />
          <path d="M0,0 L10.5,9 L0,18" fill="#111111" stroke="#FFB81C" stroke-width="2.2" />
          <path d="M0,0 L10.5,9 H24 M0,18 L10.5,9" fill="none" stroke="#FFFFFF" stroke-width="4.4" />
          <path d="M0,0 L10.5,9 H24 M0,18 L10.5,9" fill="none" stroke="#007749" stroke-width="2.6" />
        </template>
        <!-- Chile -->
        <template v-else-if="spec.id === 'cl'">
          <rect x="0" y="0" width="24" height="9" fill="#FFFFFF" />
          <rect x="0" y="9" width="24" height="9" fill="#D52B1E" />
          <rect x="0" y="0" width="9" height="9" fill="#0039A6" />
          <polygon points="4.5,2.2 5.1,4 7,4 5.5,5.1 6.1,6.9 4.5,5.8 2.9,6.9 3.5,5.1 2,4 3.9,4" fill="#FFFFFF" />
        </template>
        <!-- Colombia -->
        <template v-else-if="spec.id === 'co'">
          <rect x="0" y="0" width="24" height="9" fill="#FCD116" />
          <rect x="0" y="9" width="24" height="4.5" fill="#003893" />
          <rect x="0" y="13.5" width="24" height="4.5" fill="#CE1126" />
        </template>
        <!-- Nepal -->
        <template v-else-if="spec.id === 'np'">
          <rect x="0" y="0" width="24" height="18" fill="#FFFFFF" />
          <polygon points="3,1.5 18,8 8.5,8 19.5,16.5 3,16.5" fill="#DC143C" stroke="#003893" stroke-width="1.2" />
          <circle cx="7.4" cy="13" r="1.5" fill="#FFFFFF" />
          <circle cx="7.2" cy="6.2" r="1.2" fill="#FFFFFF" />
        </template>
        <!-- Thailand -->
        <template v-else-if="spec.id === 'th'">
          <rect x="0" y="0" width="24" height="3" fill="#A51931" />
          <rect x="0" y="3" width="24" height="3" fill="#FFFFFF" />
          <rect x="0" y="6" width="24" height="6" fill="#2D2A4A" />
          <rect x="0" y="12" width="24" height="3" fill="#FFFFFF" />
          <rect x="0" y="15" width="24" height="3" fill="#A51931" />
        </template>
        <!-- Singapore -->
        <template v-else-if="spec.id === 'sg'">
          <rect x="0" y="0" width="24" height="9" fill="#EF3340" />
          <rect x="0" y="9" width="24" height="9" fill="#FFFFFF" />
          <circle cx="5.4" cy="4.5" r="2.7" fill="#FFFFFF" />
          <circle cx="6.4" cy="4.5" r="2.2" fill="#EF3340" />
          <circle cx="8.6" cy="4.5" r="1.1" fill="#FFFFFF" />
        </template>
        <!-- Qatar / Bahrain -->
        <template v-else-if="spec.id === 'qa' || spec.id === 'bh'">
          <rect x="0" y="0" width="24" height="18" :fill="spec.id === 'qa' ? '#8D1B3D' : '#CE1126'" />
          <polygon points="0,0 7,0 9.2,2.2 7,4.5 9.2,6.7 7,9 9.2,11.2 7,13.5 9.2,15.7 7,18 0,18" fill="#FFFFFF" />
        </template>
        <!-- Kenya -->
        <template v-else-if="spec.id === 'ke'">
          <rect x="0" y="0" width="24" height="5.2" fill="#111111" />
          <rect x="0" y="5.2" width="24" height="1.1" fill="#FFFFFF" />
          <rect x="0" y="6.3" width="24" height="5.4" fill="#BB0000" />
          <rect x="0" y="11.7" width="24" height="1.1" fill="#FFFFFF" />
          <rect x="0" y="12.8" width="24" height="5.2" fill="#006600" />
          <ellipse cx="12" cy="9" rx="2.1" ry="3.8" fill="#BB0000" stroke="#FFFFFF" stroke-width="0.6" />
        </template>
        <!-- Georgia -->
        <template v-else-if="spec.id === 'ge'">
          <rect x="0" y="0" width="24" height="18" fill="#FFFFFF" />
          <rect x="10.2" y="0" width="3.6" height="18" fill="#FF0000" />
          <rect x="0" y="7.2" width="24" height="3.6" fill="#FF0000" />
          <g fill="#FF0000">
            <rect x="4.5" y="2.6" width="1.2" height="2.6" /><rect x="3.8" y="3.3" width="2.6" height="1.2" />
            <rect x="18.3" y="2.6" width="1.2" height="2.6" /><rect x="17.6" y="3.3" width="2.6" height="1.2" />
            <rect x="4.5" y="12.8" width="1.2" height="2.6" /><rect x="3.8" y="13.5" width="2.6" height="1.2" />
            <rect x="18.3" y="12.8" width="1.2" height="2.6" /><rect x="17.6" y="13.5" width="2.6" height="1.2" />
          </g>
        </template>
      </template>
    </svg>

    <!-- Crisp ISO fallback badge for rare countries -->
    <span
      v-else
      class="flex h-full w-full items-center justify-center bg-muted font-mono font-bold leading-none text-muted-foreground"
      :class="fallbackTextClass"
    >
      {{ spec.label }}
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { resolveCountryFlagSpec } from '../../utils/smsIcons'

const props = withDefaults(defineProps<{
  countryName?: string
  countryCode?: string
  size?: 'xs' | 'sm' | 'md'
}>(), {
  size: 'md',
})

const resolved = computed(() => resolveCountryFlagSpec(props.countryName, props.countryCode))
const spec = computed(() => resolved.value.spec)

const sizeClass = computed(() => {
  if (props.size === 'xs') return 'h-3 w-4'
  if (props.size === 'sm') return 'h-[15px] w-5'
  return 'h-[18px] w-6'
})

const fallbackTextClass = computed(() => {
  if (props.size === 'xs') return 'text-[7px]'
  if (props.size === 'sm') return 'text-[8px]'
  return 'text-[9px]'
})
</script>
