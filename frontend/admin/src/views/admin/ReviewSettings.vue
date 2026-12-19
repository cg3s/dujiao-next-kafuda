<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Gift, Save, ShieldCheck, Star } from 'lucide-vue-next'
import { reviewAPI, type ReviewSettings } from '@/api/reviews'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { useAdminAuthStore } from '@/stores/auth'
import { notifySuccess } from '@/utils/notify'

const auth = useAdminAuthStore()
const { t } = useI18n()
const canEdit = computed(() => auth.hasPermission('PUT:/admin/settings/reviews'))
const form = ref<ReviewSettings>()
const saved = ref<ReviewSettings>()
const loading = ref(false)
const saving = ref(false)
const dirty = computed(() => JSON.stringify(form.value) !== JSON.stringify(saved.value))
const modes = ['manual', 'auto'] as const
const controls = ['enabled', 'guest_enabled', 'allow_edit'] as const
const limits = {
  review_days: [0, 365], max_length: [1, 500], low_rating: [1, 4], reward_chances: [1, 10],
} as const
const validation = computed(() => {
  const value = form.value
  if (!value) return ''
  for (const field of Object.keys(limits) as Array<keyof typeof limits>) {
    const [min, max] = limits[field]
    if (!Number.isInteger(value[field]) || value[field] < min || value[field] > max) {
      return t('reviews.config.invalid', { field: t('reviews.config.' + field), min, max })
    }
  }
  return ''
})

function apply(settings: ReviewSettings) {
  saved.value = settings
  form.value = { ...settings }
}

async function load() {
  loading.value = true
  try {
    apply(await reviewAPI.settings())
  } catch {
    form.value = undefined
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!form.value || !canEdit.value || !dirty.value || validation.value || saving.value) return
  saving.value = true
  const data = { ...form.value }
  try {
    apply(await reviewAPI.saveSettings(data) ?? data)
    notifySuccess(t('admin.common.operationSuccess'))
  } catch {
    // The API client displays the error. Keep unsaved changes available for retry.
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold tracking-tight">{{ t('reviews.settings') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('reviews.config.intro') }}</p>
      </div>
      <Button v-if="auth.hasPermission('GET:/admin/reviews')" variant="outline" as-child>
        <router-link to="/reviews"><Star />{{ t('reviews.title') }}</router-link>
      </Button>
    </header>
    <div v-if="loading" class="h-40 animate-pulse rounded-xl bg-muted" />
    <Button v-else-if="!form" variant="outline" @click="load">{{ t('admin.common.refresh') }}</Button>
    <form v-else @submit.prevent="save">
      <fieldset class="min-w-0 space-y-4" :disabled="saving || !canEdit">
        <section class="divide-y rounded-xl border bg-card px-5 shadow-sm">
          <label v-for="field in controls" :key="field" class="flex items-center justify-between gap-4 py-4">
            <span>
              <span class="text-sm font-semibold">{{ t('reviews.config.' + field) }}</span>
              <span class="mt-1 block text-xs leading-5 text-muted-foreground">{{ t('reviews.config.' + field + 'Hint') }}</span>
            </span>
            <Switch v-model="form[field]" :data-setting="field" :disabled="saving || !canEdit" />
          </label>
          <div class="grid gap-4 py-4 sm:grid-cols-2">
            <label class="text-sm font-medium">
              {{ t('reviews.config.review_days') }}
              <Input v-model.number="form.review_days" class="mt-2" name="review_days" type="number" required
                :min="limits.review_days[0]" :max="limits.review_days[1]" />
              <span class="mt-1 block text-xs font-normal text-muted-foreground">{{ t('reviews.config.daysHint') }}</span>
            </label>
            <label class="text-sm font-medium">
              {{ t('reviews.config.max_length') }}
              <Input v-model.number="form.max_length" class="mt-2" name="max_length" type="number" required
                :min="limits.max_length[0]" :max="limits.max_length[1]" />
              <span class="mt-1 block text-xs font-normal text-muted-foreground">{{ t('reviews.config.lengthHint') }}</span>
            </label>
          </div>
        </section>
        <section class="space-y-4 rounded-xl border bg-card p-5 shadow-sm">
          <h2 class="flex items-center gap-2 font-semibold"><ShieldCheck class="size-4" />{{ t('reviews.config.moderation') }}</h2>
          <div class="grid gap-3 sm:grid-cols-2">
            <button v-for="mode in modes" :key="mode" type="button" :aria-pressed="form.moderation === mode" :data-mode="mode"
              class="rounded-lg border p-3 text-left transition-colors hover:bg-muted/60 aria-pressed:border-primary aria-pressed:bg-primary/5"
              @click="form.moderation = mode">
              <span class="flex items-center gap-2 text-sm font-semibold">
                {{ t('reviews.config.' + mode) }}<Check v-if="form.moderation === mode" class="ml-auto size-4" />
              </span>
              <span class="mt-1 block text-xs leading-5 text-muted-foreground">{{ t('reviews.config.' + mode + 'Hint') }}</span>
            </button>
          </div>
          <label class="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
            <span>
              <span class="text-sm font-medium">{{ t('reviews.config.low_rating') }}</span>
              <span class="mt-1 block text-xs text-muted-foreground">{{ t('reviews.config.lowHint') }}</span>
            </span>
            <Input v-model.number="form.low_rating" class="w-28" name="low_rating" type="number" required
              :min="limits.low_rating[0]" :max="limits.low_rating[1]" />
          </label>
        </section>
        <section class="space-y-4 rounded-xl border bg-card p-5 shadow-sm">
          <label class="flex items-center justify-between gap-3">
            <span class="flex items-center gap-2 font-semibold"><Gift class="size-4" />{{ t('reviews.config.reward') }}</span>
            <Switch v-model="form.reward_enabled" data-setting="reward_enabled" :disabled="saving || !canEdit" />
          </label>
          <p class="text-sm leading-6 text-muted-foreground">{{ t('reviews.config.rewardHint') }}</p>
          <label class="flex flex-wrap items-center justify-between gap-3">
            <span class="text-sm font-medium">{{ t('reviews.config.reward_chances') }}</span>
            <Input v-model.number="form.reward_chances" class="w-28" name="reward_chances" type="number" required
              :min="limits.reward_chances[0]" :max="limits.reward_chances[1]" />
          </label>
          <p v-if="form.reward_enabled && !form.enabled" class="text-sm text-amber-700 dark:text-amber-400">
            {{ t('reviews.config.paused') }}
          </p>
        </section>
      </fieldset>
      <div v-if="canEdit" class="sticky bottom-0 mt-4 flex flex-wrap items-center justify-end gap-3 border-t bg-background/95 py-3 backdrop-blur">
        <p v-if="validation" role="alert" class="mr-auto text-sm text-destructive">{{ validation }}</p>
        <Button v-if="saved" type="button" variant="outline" :disabled="saving || !dirty" @click="apply(saved)">
          {{ t('admin.common.reset') }}
        </Button>
        <Button type="submit" :disabled="saving || !dirty || !!validation">
          <Save />{{ t(saving ? 'admin.common.submitting' : 'admin.common.save') }}
        </Button>
      </div>
    </form>
  </div>
</template>
