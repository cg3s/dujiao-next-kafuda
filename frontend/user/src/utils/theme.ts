import { ref, watch, watchEffect } from 'vue'
import { storefrontPalette } from '../../../shared/storefrontTheme.ts'
import { preferenceStorage } from './memberView'

// 用户主动点击切换后的选择。站点默认主题单独缓存，避免把默认值当成用户偏好。
const THEME_CHOICE_KEY = 'dujiao_theme_choice'
// 升级前的键：老访客手动选过的主题，首次加载时迁移到新键，避免升级后被重置。
const LEGACY_THEME_KEY = 'dujiao_theme'
// 最近一次站点返回的默认主题，用于首帧渲染，避免配置返回前先闪一下相反的主题。
const SITE_DEFAULT_KEY = 'dujiao_theme_site_default'

type Theme = 'light' | 'dark'
export type ThemeMode = 'light' | 'dark' | 'system'

const isTheme = (value: unknown): value is Theme => value === 'light' || value === 'dark'

const getSystemTheme = (): Theme => {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

const resolveMode = (mode: unknown): Theme => {
    if (mode === 'light' || mode === 'dark') return mode
    if (mode === 'system') return getSystemTheme()
    return 'light'
}

const readStorage = (key: string): string | null => {
    try {
        return preferenceStorage().getItem(key)
    } catch {
        return null
    }
}

const writeStorage = (key: string, value: string) => {
    try {
        preferenceStorage().setItem(key, value)
    } catch {
        // 隐私模式下 localStorage 不可写，忽略即可
    }
}

const getSavedTheme = (): Theme | null => {
    const saved = readStorage(THEME_CHOICE_KEY)
    if (isTheme(saved)) return saved
    // 兼容升级前的选择：迁移到新键后继续沿用，老用户不会被站点默认主题覆盖。
    const legacy = readStorage(LEGACY_THEME_KEY)
    if (isTheme(legacy)) {
        writeStorage(THEME_CHOICE_KEY, legacy)
        return legacy
    }
    return null
}

// 首帧按「用户选择 → 上次站点默认 → light」渲染，配置返回后由 initTheme 校正。
const theme = ref<Theme>(getSavedTheme() ?? resolveMode(readStorage(SITE_DEFAULT_KEY)))

const applyTheme = (newTheme: Theme) => {
    const root = document.documentElement
    root.classList.toggle('dark', newTheme === 'dark')
}

/**
 * 站点配置加载后调用：用户手动选择过主题就尊重用户，否则使用站点默认主题。
 * 未配置时回落到 light，与后台「默认主题」的默认值保持一致。
 * 同时缓存站点默认主题，下次首帧直接按它渲染，避免先渲染错误主题再切换造成的闪烁。
 */
export const initTheme = (mode?: unknown) => {
    if (mode === 'light' || mode === 'dark' || mode === 'system') {
        writeStorage(SITE_DEFAULT_KEY, mode)
    }
    theme.value = getSavedTheme() ?? resolveMode(mode)
}

watch(theme, applyTheme, { immediate: true })

// The document root covers both the active layout and dialogs teleported to body.
// Only own the storefront variables so clearing the choice restores template defaults.
export function useStorefrontColor(getColor: () => unknown) {
    watchEffect((onCleanup) => {
        const palette = storefrontPalette(getColor(), theme.value === 'dark')
        if (!palette || typeof document === 'undefined') return
        const root = document.documentElement
        const vars = {
            '--storefront-primary': palette.primary,
            '--storefront-foreground': palette.foreground,
            '--storefront-hover': palette.hover,
            '--storefront-accent': palette.accent,
            '--storefront-accent-hover': palette.accentHover,
            '--storefront-accent-ink': theme.value === 'dark' ? '#0b1020' : '#ffffff',
            '--storefront-soft': palette.soft,
        }
        for (const [key, value] of Object.entries(vars)) root.style.setProperty(key, value)
        root.classList.add('storefront-themed')
        onCleanup(() => {
            root.classList.remove('storefront-themed')
            for (const key of Object.keys(vars)) root.style.removeProperty(key)
        })
    })
}

export const useTheme = () => {
    const toggleTheme = () => {
        const next: Theme = theme.value === 'dark' ? 'light' : 'dark'
        theme.value = next
        writeStorage(THEME_CHOICE_KEY, next)
    }

    return {
        theme,
        toggleTheme
    }
}
