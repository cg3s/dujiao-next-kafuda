export const groupBuyTabs = ['campaigns', 'groups', 'reconciliation', 'audit', 'controls'] as const
export type GroupBuyTab = typeof groupBuyTabs[number]

export function groupBuyPermission(path: string, method = 'GET') {
  return method + ':/admin/group-buys/' + path
}

export const groupBuyPermissions = groupBuyTabs.map(tab => groupBuyPermission(tab))
