// Legacy invoice settings have no menu flag, so keep their existing visibility.
export function invoiceMenuVisible(config?: { enabled?: boolean; show_menu_entry?: boolean } | null): boolean {
  return config?.enabled === true && config.show_menu_entry !== false
}

// Explicitly hiding the service menu also hides custom internal navigation to that page.
export function isInvoiceMenuLink(path: string): boolean {
  return path.split(/[?#]/, 1)[0]?.replace(/\/+$/, '') === '/invoice'
}
