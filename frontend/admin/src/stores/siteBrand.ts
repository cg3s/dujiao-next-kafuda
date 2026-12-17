import { defineStore } from 'pinia'
import type { LocalizedText } from '@/api/types'
import { applySiteIcon } from '@/utils/favicon'
import { getLocalizedText } from '@/utils/format'
import { getImageUrl } from '@/utils/image'

interface SiteBrand {
  site_name?: string
  site_url?: string
  site_icon?: string
  site_logo?: string
  logo_adapt_dark?: boolean
  show_site_name?: boolean
  site_description?: LocalizedText
}

export const useSiteBrandStore = defineStore('admin-site-brand', {
  state: () => ({
    brand: null as SiteBrand | null,
    seoTitle: null as LocalizedText | null,
  }),
  getters: {
    name: state => state.brand?.site_name?.trim() || '',
    title(): string {
      return getLocalizedText(this.seoTitle).trim() || this.name
    },
    logo: state => getImageUrl(state.brand?.site_logo?.trim()),
    adaptLogoDark: state => state.brand?.logo_adapt_dark === true,
    showSiteName: state => state.brand?.show_site_name !== false,
    description: state => getLocalizedText(state.brand?.site_description).trim(),
  },
  actions: {
    applyConfig(config?: { brand?: SiteBrand; seo?: { title?: LocalizedText } }) {
      this.brand = config?.brand ?? null
      this.seoTitle = config?.seo?.title ?? null
      applySiteIcon(this.brand?.site_icon)
    },
  },
})
