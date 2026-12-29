<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Activity, ClipboardList, Settings2, UsersRound, WalletCards } from 'lucide-vue-next'
import { useAdminAuthStore } from '@/stores/auth'
import { groupBuyTabs, groupBuyPermission, type GroupBuyTab } from '@/utils/groupBuyPermissions'
import { Button } from '@/components/ui/button'
import Campaigns from './groupBuys/Campaigns.vue'
import Records from './groupBuys/Records.vue'
import Controls from './groupBuys/Controls.vue'

const { t } = useI18n()
const auth = useAdminAuthStore()
const icons = { campaigns: ClipboardList, groups: UsersRound, reconciliation: WalletCards, audit: Activity, controls: Settings2 }
const tabs = computed(() => groupBuyTabs.filter(key => auth.hasPermission(groupBuyPermission(key))))
const selected = ref<GroupBuyTab>()
const active = computed(() => tabs.value.find(key => key === selected.value) ?? tabs.value[0])
useAdminQuery({ tab: queryValue(selected, tabs.value) })
</script>

<template>
  <div class="mx-auto max-w-screen-xl space-y-5 text-sm">
    <header>
      <h1 class="text-xl font-semibold tracking-tight">{{ t('groupBuys.title') }}</h1>
      <p class="mt-1 text-muted-foreground">{{ t('groupBuys.intro') }}</p>
    </header>
    <nav v-if="tabs.length > 1" class="flex flex-wrap gap-1 rounded-lg border bg-muted/30 p-1">
      <Button v-for="tab in tabs" :key="tab" :data-tab="tab" :variant="tab === active ? 'secondary' : 'ghost'"
        :aria-pressed="active === tab" :class="{ 'bg-background shadow-sm': active === tab }" @click="selected = tab">
        <component :is="icons[tab]" class="size-4" />{{ t('groupBuys.' + tab) }}
      </Button>
    </nav>
    <Campaigns v-if="active === 'campaigns'" />
    <Controls v-else-if="active === 'controls'" />
    <Records v-else-if="active" :key="active" :tab="active" />
  </div>
</template>
