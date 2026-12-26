<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Palette, Pipette, RotateCcw } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { normalizeStorefrontColor, storefrontPalette } from '../../../../../shared/storefrontTheme'

const color = defineModel<string>({ required: true })
const { t } = useI18n()
const presets = {
  emerald: '#047857',
  teal: '#0E7490',
  blue: '#2563EB',
  indigo: '#4F46E5',
  violet: '#7C3AED',
  rose: '#BE185D',
  orange: '#C2410C',
  slate: '#334155',
}
const selected = computed(() => normalizeStorefrontColor(color.value))
const invalid = computed(() => Boolean(color.value.trim() && !selected.value))
const previews = computed(() => [
  { dark: false, palette: storefrontPalette(selected.value) },
  { dark: true, palette: storefrontPalette(selected.value, true) },
])
</script>

<template>
  <section class="rounded-xl border border-border bg-card" aria-labelledby="storefront-theme-title">
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/40 px-6 py-4">
      <div class="min-w-48 flex-1">
        <h2 id="storefront-theme-title" class="text-lg font-semibold">{{ t('admin.settings.template.color.title') }}</h2>
        <p class="mt-1 text-xs leading-relaxed text-muted-foreground">{{ t('admin.settings.template.color.hint') }}</p>
      </div>
      <Button type="button" variant="outline" size="sm" :disabled="!color" @click="color = ''">
        <RotateCcw class="size-3.5" aria-hidden="true" />
        {{ t('admin.settings.template.color.reset') }}
      </Button>
    </div>
    <div class="grid items-start gap-6 p-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
      <div class="min-w-0 space-y-4">
        <fieldset class="min-w-0">
          <legend class="mb-2 text-xs font-medium text-muted-foreground">{{ t('admin.settings.template.color.presets') }}</legend>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <button
              v-for="(hex, name) in presets" :key="name" type="button"
              class="flex items-center gap-2 rounded-lg border px-2.5 py-2 text-left text-xs font-medium transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
              :class="selected === hex ? 'border-foreground bg-muted' : 'border-border'"
              :aria-pressed="selected === hex" :title="hex" @click="color = hex"
            >
              <span class="grid size-5 shrink-0 place-items-center rounded-full ring-1 ring-inset ring-black/10" :style="{ backgroundColor: hex }">
                <Check v-if="selected === hex" class="size-3.5 text-white" :stroke-width="3" aria-hidden="true" />
              </span>
              {{ t(`admin.settings.template.color.${name}`) }}
            </button>
          </div>
        </fieldset>
        <div class="space-y-2">
          <Label for="storefront-theme-color" class="text-xs text-muted-foreground">{{ t('admin.settings.template.color.custom') }}</Label>
          <div class="flex max-w-xs items-center gap-2">
            <label class="relative grid size-9 shrink-0 cursor-pointer place-items-center rounded-md border bg-muted focus-within:ring-2 focus-within:ring-ring">
              <span v-if="selected" class="size-7 rounded" :style="{ backgroundColor: selected }" />
              <Pipette v-else class="size-4" aria-hidden="true" />
              <input
                type="color" :aria-label="t('admin.settings.template.color.picker')" :value="selected || presets.indigo"
                class="absolute inset-0 size-full cursor-pointer opacity-0"
                @input="color = normalizeStorefrontColor(($event.target as HTMLInputElement).value)"
              />
            </label>
            <Input
              id="storefront-theme-color" :model-value="color" class="font-mono text-sm" autocomplete="off" :spellcheck="false"
              :placeholder="t('admin.settings.template.color.auto')" :aria-invalid="invalid"
              :aria-describedby="invalid ? 'storefront-theme-error' : undefined"
              @update:model-value="color = String($event)"
            />
          </div>
          <p v-if="invalid" id="storefront-theme-error" class="text-xs text-destructive">{{ t('admin.settings.template.color.invalid') }}</p>
        </div>
      </div>
      <div class="space-y-2">
        <h3 class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.template.color.preview') }}</h3>
        <div class="overflow-hidden rounded-lg border border-border">
          <template v-for="{ dark, palette } in previews" :key="String(dark)">
            <div v-if="palette" class="flex flex-wrap items-center gap-3 px-4 py-5 text-xs font-medium"
              :class="dark ? 'bg-zinc-950 text-zinc-300' : 'bg-white text-zinc-600'">
              <span>{{ t(dark ? 'admin.settings.template.themeDark' : 'admin.settings.template.themeLight') }}</span>
              <span class="inline-flex items-center gap-1 rounded-md border px-2 py-1.5"
                :style="{ borderColor: palette.accent, color: palette.accent, backgroundColor: palette.soft }">
                <Check class="size-3.5" aria-hidden="true" />{{ t('admin.settings.template.color.monthly') }}
              </span>
              <span class="underline underline-offset-2" :style="{ color: palette.accent }">{{ t('admin.settings.template.color.details') }}</span>
              <span class="ml-auto rounded-md px-3 py-2 font-semibold" :style="{ backgroundColor: palette.primary, color: palette.foreground }">
                {{ t('admin.settings.template.color.buy') }}
              </span>
            </div>
          </template>
          <div v-if="!selected" class="flex min-h-36 flex-col items-center justify-center gap-2 bg-muted/20 px-4 text-center text-xs text-muted-foreground">
            <Palette class="size-6" aria-hidden="true" />
            {{ t(invalid ? 'admin.settings.template.color.invalidPreview' : 'admin.settings.template.color.autoPreview') }}
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
