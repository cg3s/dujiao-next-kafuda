import { defineStore } from 'pinia'
import type { LocalizedText } from '@/api/types'
import { getLocalizedText } from '@/utils/format'

interface SiteBrand {
  site_name?: string
  site_description?: LocalizedText
}

export const useSiteBrandStore = defineStore('admin-site-brand', {
  state: () => ({ brand: null as SiteBrand | null }),
  getters: {
    name: state => state.brand?.site_name?.trim() || '',
    description: state => getLocalizedText(state.brand?.site_description).trim(),
  },
})
