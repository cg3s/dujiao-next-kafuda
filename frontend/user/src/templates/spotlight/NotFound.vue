<template>
  <div class="flex flex-1 flex-col justify-center py-12">
    <div class="sp-container">
      <div class="sp-card mx-auto max-w-lg px-7 py-12 text-center sm:px-10">
        <p class="font-mono text-6xl font-bold tracking-tighter tabular-nums text-foreground sm:text-7xl">
          404
        </p>
        <h1 class="mt-4 text-xl font-semibold tracking-[-0.025em] text-foreground sm:text-2xl">
          {{ t('notFoundPage.title') }}
        </h1>
        <p class="mt-2.5 text-sm leading-relaxed text-muted-foreground">
          {{ t('notFoundPage.description', { site: brandSiteName }) }}
        </p>

        <div class="mt-7 flex flex-col items-center justify-center gap-2.5 sm:flex-row">
          <RouterLink
            to="/"
            class="sp-btn-primary inline-flex h-11 w-full items-center justify-center gap-1.5 px-6 text-xs font-semibold sm:w-auto"
          >
            <Home class="h-3.5 w-3.5" />
            <span>{{ t('notFoundPage.backHome') }}</span>
          </RouterLink>
          <RouterLink
            to="/products"
            class="inline-flex h-11 w-full items-center justify-center gap-1.5 rounded-xl border border-border bg-card px-5 text-xs font-medium text-foreground transition-colors hover:bg-secondary sm:w-auto"
          >
            <LayoutGrid class="h-3.5 w-3.5 opacity-75" />
            <span>{{ t('spotlight.nav.allProducts') }}</span>
          </RouterLink>
          <button
            type="button"
            class="inline-flex h-11 w-full items-center justify-center gap-1.5 rounded-xl px-4 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground sm:w-auto"
            @click="goBack"
          >
            <ArrowLeft class="h-3.5 w-3.5" />
            <span>{{ t('notFoundPage.backPrevious') }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Home, LayoutGrid } from 'lucide-vue-next'
import { useNotFound } from '../../composables/useNotFound'

const { t } = useI18n()
const { brandSiteName, goBack } = useNotFound()
</script>
