<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowRight, CircleDollarSign, Flag, Sparkles, Undo2, UserPlus } from 'lucide-vue-next'
import { earningGroups, type EarningKey, type EarningRules, type PointSettings } from '@/api/points'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { validRule } from './form'

const props = defineProps<{
  settings: PointSettings
  editable: boolean
  busy: boolean
  changed: EarningKey[]
}>()
const rules = defineModel<EarningRules>('rules', { required: true })
const emit = defineEmits<{ save: [key: EarningKey]; registration: [] }>()
const { t } = useI18n()
const icons = { amounts: CircleDollarSign, milestones: Flag, participation: Sparkles }

function reset(key: EarningKey) {
  const saved = props.settings.earning_rules?.[key]
  if (saved) rules.value[key] = { ...saved }
}
</script>

<template>
  <div class="grid min-w-0 gap-6">
    <header class="grid gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-sm text-muted-foreground">{{ t('points.earn.scope') }}</p>
        <span v-if="changed.length" class="text-xs font-medium text-amber-700 dark:text-amber-300" role="status">
          {{ t('points.earn.pending', { n: changed.length }) }}
        </span>
      </div>
      <button type="button" class="flex flex-wrap items-center gap-3 rounded-xl border bg-card px-4 py-3 text-left shadow-sm hover:bg-muted/40"
        :disabled="busy" @click="emit('registration')">
        <UserPlus class="size-4 shrink-0" />
        <span class="font-medium">{{ t('points.rewards') }}</span>
        <span class="text-sm text-muted-foreground">{{ t(settings.registration_enabled ? 'points.earn.welcome' : 'points.earn.off', { n: settings.registration_points }) }}</span>
        <span class="ml-auto inline-flex items-center gap-1 text-xs font-medium text-indigo-700 dark:text-indigo-300">
          {{ t('points.earn.registration') }}<ArrowRight class="size-4" />
        </span>
      </button>
    </header>

    <section v-for="(keys, group) in earningGroups" :key="group" class="grid min-w-0 gap-3">
      <div>
        <h2 class="inline-flex items-center gap-2 font-semibold">
          <component :is="icons[group]" class="size-4" />{{ t('points.earn.' + group) }}
        </h2>
        <p v-if="group === 'amounts'" class="mt-1 text-xs leading-5 text-muted-foreground">{{ t('points.earn.rounding') }}</p>
      </div>
      <div class="grid gap-3 md:grid-cols-2" :class="group === 'participation' ? '2xl:grid-cols-4' : 'xl:grid-cols-3'">
        <form v-for="key in keys" :key="key" :data-rule="key"
          class="flex min-w-0 flex-col gap-3 rounded-2xl border bg-card p-4 shadow-sm"
          :class="{ 'border-amber-500/70': changed.includes(key) }"
          @submit.prevent="emit('save', key)">
          <div class="flex items-center justify-between gap-3">
            <h3 class="font-medium">{{ t('points.kinds.' + key) }}</h3>
            <Switch v-model="rules[key].enabled" :aria-label="t('points.kinds.' + key)" :disabled="busy || !editable" />
          </div>
          <p class="flex-1 text-xs leading-5 text-muted-foreground">{{ t('points.earn.hints.' + key) }}</p>

          <fieldset class="grid min-w-0 gap-3" :class="{ 'grid-cols-2': group === 'amounts' }" :disabled="busy || !editable">
            <label v-if="group === 'amounts'" class="grid min-w-0 content-between gap-1.5 text-xs">
              {{ t('points.earn.unit') }}
              <Input v-model.number="rules[key].unit" :name="key + '_unit'" type="number"
                required min="1" max="999999" step="1" inputmode="numeric" />
            </label>
            <label class="grid min-w-0 content-between gap-1.5 text-xs">
              {{ t('points.earn.award') }}
              <Input v-model.number="rules[key].points" :name="key + '_points'" type="number"
                required min="1" max="999999" step="1" inputmode="numeric" />
            </label>
          </fieldset>

          <p v-if="!validRule(key, rules[key])" class="text-xs text-destructive" role="alert">{{ t('points.numberHint') }}</p>
          <p v-else-if="group === 'amounts'" class="rounded-lg bg-indigo-500/10 px-3 py-2 text-xs leading-5 text-indigo-800 dark:text-indigo-200">
            {{ t('points.earn.example', { amount: 128, n: Math.floor(128 / rules[key].unit) * rules[key].points }) }}
          </p>
          <footer class="flex flex-wrap items-center justify-between gap-2">
            <span class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
              <span class="size-1.5 rounded-full" :class="changed.includes(key) ? 'bg-amber-500' : rules[key].enabled ? 'bg-emerald-500' : 'bg-muted-foreground/60'" />
              {{ t(changed.includes(key) ? 'points.earn.unsaved' : rules[key].enabled ? 'points.earn.on' : 'points.earn.off') }}
            </span>
            <div v-if="editable" class="flex items-center gap-2">
              <Button v-if="changed.includes(key)" type="button" variant="ghost" size="sm" :disabled="busy"
                :title="t('points.earn.undo')" :aria-label="t('points.earn.undo')" @click="reset(key)"><Undo2 /></Button>
              <Button size="sm" type="submit" :variant="changed.includes(key) ? 'default' : 'outline'"
                :disabled="busy || !changed.includes(key) || !validRule(key, rules[key])">
                {{ t('points.earn.save') }}
              </Button>
            </div>
          </footer>
        </form>
      </div>
    </section>
    <p class="rounded-xl bg-muted/50 p-4 text-xs leading-5 text-muted-foreground">{{ t('points.earn.reversals') }}</p>
  </div>
</template>
