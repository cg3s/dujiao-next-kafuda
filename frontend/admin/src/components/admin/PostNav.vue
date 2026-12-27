<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useAdminAuthStore } from '@/stores/auth'

const { t } = useI18n()
const auth = useAdminAuthStore()
const tabs = [
  { path: '/posts/blog', label: 'admin.posts.tabs.blog', permission: 'GET:/admin/posts' },
  { path: '/posts/categories', label: 'admin.navItems.postCategories', permission: 'GET:/admin/post-categories' },
  { path: '/posts/tags', label: 'admin.navItems.postTags', permission: 'GET:/admin/post-tags' },
  { path: '/posts/notice', label: 'admin.posts.tabs.notice', permission: 'GET:/admin/posts' },
]
</script>

<template>
  <nav class="flex gap-4 overflow-x-auto border-b sm:gap-6" :aria-label="t('admin.posts.title')">
    <RouterLink v-for="tab in tabs.filter(item => auth.hasPermission(item.permission))" :key="tab.path"
      :to="tab.path" class="shrink-0 border-b-2 border-transparent px-1 pb-2.5 text-sm font-medium text-muted-foreground hover:text-foreground"
      exact-active-class="!border-primary !text-primary">
      {{ t(tab.label) }}
    </RouterLink>
  </nav>
</template>
