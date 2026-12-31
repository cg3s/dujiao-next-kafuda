import type { StorefrontTemplate } from '../templates/registry'

interface ActivitySettings {
  activities_position?: string
}

// Menu activities follow the shopper across routes. Home rows are exclusive to
// the actual landing page, including when other pages reuse its component.
export function homeActivitySlot(
  template: StorefrontTemplate,
  settings: { aurora_config?: ActivitySettings; spotlight_config?: ActivitySettings },
  routeName: unknown,
) {
  const config = template === 'aurora' ? settings.aurora_config
    : template === 'spotlight' ? settings.spotlight_config : undefined
  if (config?.activities_position === 'menu') return 'menu'
  return routeName === 'home' && config?.activities_position !== 'hidden' ? 'home' : null
}
