<script setup lang="ts">
import { watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterView } from 'vue-router'
import NoticeHost from '@/components/NoticeHost.vue'
import ConfirmDialogHost from '@/components/ConfirmDialogHost.vue'
import ReloginDialogHost from '@/components/ReloginDialogHost.vue'
import { useSiteBrandStore } from '@/stores/siteBrand'
import SiteLogoFilter from '../../shared/SiteLogoFilter.vue'

const { t, locale } = useI18n()
const savedLocale = localStorage.getItem('admin_locale')
if (savedLocale) locale.value = savedLocale

const site = useSiteBrandStore()
const defaultTitle = document.title
watchEffect(() => {
  document.title = site.title ? t('admin.layout.documentTitle', { title: site.title }) : defaultTitle
})
</script>

<template>
  <SiteLogoFilter />
  <RouterView />
  <NoticeHost />
  <ConfirmDialogHost />
  <ReloginDialogHost />
</template>
