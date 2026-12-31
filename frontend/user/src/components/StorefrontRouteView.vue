<template>
  <template v-if="feed">
    <SpotlightRebateDock v-if="mode === 'side'" :feed="feed" side />
    <div v-else-if="mode === 'stage'" :class="container" class="flex justify-center pt-4">
      <SpotlightRebateDock :feed="feed" :side="false" />
    </div>
    <HomeRebateBar v-else-if="feed.position === 'above'" :feed="feed" :class="[container, fixedNav ? 'pt-24' : 'pt-5']" />
  </template>
  <RouterView v-slot="{ Component, route }">
    <Transition name="page-fade" mode="out-in">
      <component :is="Component" :key="route.name === 'checkout'
        ? JSON.stringify([route.query.mode, route.query.direct, route.query.product, route.query.sku, route.query.qty])
        : undefined" />
    </Transition>
  </RouterView>
  <HomeRebateBar v-if="feed && mode === 'inline' && feed.position === 'below'" :feed="feed" :class="container" class="pb-8 pt-4" />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useRebateBar } from '../composables/useRebateBar'
import { getActiveTemplate } from '../templates/registry'
import { useAppStore } from '../stores/app'
import { readAuroraConfig } from '../templates/aurora/utils/auroraConfig'
import { spotlightRebateMode } from '../utils/rebateBar'

const HomeRebateBar = defineAsyncComponent(() => import('./HomeRebateBar.vue'))
const SpotlightRebateDock = defineAsyncComponent(() => import('../templates/spotlight/components/SpotlightRebateDock.vue'))
const template = getActiveTemplate()
const app = useAppStore()
const supportsDock = template === 'spotlight' || template === 'aurora'
const fixedNav = template === 'classic' || template === 'atelier'
const container = template === 'spotlight' ? 'sp-container' : template === 'aurora' ? 'au-container' : 'container mx-auto px-4'
const feed = useRebateBar({ shell: true, spotlight: supportsDock })
const mode = computed(() => supportsDock
  ? spotlightRebateMode(feed.value?.settings, template === 'aurora' ? readAuroraConfig(app.config).rebate_dock : undefined)
  : 'inline')
</script>
