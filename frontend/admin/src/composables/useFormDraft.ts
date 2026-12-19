import { onBeforeUnmount, watch } from 'vue'
import { getAdminSessionId } from '@/api/session'

const keyOf = (owner: number, key: string) => `admin-form-draft:${owner}:${key}`

const readDraft = (owner: number, key: string) => {
  try {
    return sessionStorage.getItem(keyOf(owner, key))
  } catch {
    return null
  }
}

export function hasDraft(key: string): boolean {
  const owner = getAdminSessionId()
  return !!(owner && key && readDraft(owner, key))
}

export interface FormDraftOptions<T extends object> {
  /** 当前草稿键，关闭弹窗时返回空串。 */
  key: () => string
  /** 只列出允许恢复的字段，服务端维护的字段不要放进快照。 */
  snapshot: () => T
  apply: (draft: T) => void
  hasContent: (draft: T) => boolean
  delayMs?: number
}

/** 在表单加载完毕后调用 open。只有本次编辑的管理员和资源能够读写对应草稿。 */
export function useFormDraft<T extends object>(options: FormDraftOptions<T>) {
  const owner = getAdminSessionId()
  let activeKey = ''
  let timer: ReturnType<typeof setTimeout> | null = null
  let baseline: Record<string, unknown> = {}
  let revision = 0

  const clear = (key = activeKey) => {
    if (!key || !owner || owner !== getAdminSessionId()) return
    if (key === activeKey) pause()
    try {
      sessionStorage.removeItem(keyOf(owner, key))
    } catch {
      // 禁用存储时仍允许正常编辑和提交。
    }
  }

  const saveNow = () => {
    if (!activeKey || activeKey !== options.key() || !owner || owner !== getAdminSessionId()) return
    try {
      const draft = options.snapshot()
      const changes = Object.entries(draft).filter(([field, value]) =>
        JSON.stringify(value) !== JSON.stringify(baseline[field]))
      const key = keyOf(owner, activeKey)
      if (!options.hasContent(draft) || changes.length === 0) {
        sessionStorage.removeItem(key)
      } else {
        sessionStorage.setItem(key, JSON.stringify(Object.fromEntries(changes)))
      }
    } catch {
      // 隐私模式或配额不足时静默放弃。
    }
  }

  const pause = () => {
    revision++
    activeKey = ''
    if (timer) clearTimeout(timer)
    timer = null
  }

  const markClean = () => {
    pause()
    if (!owner || owner !== getAdminSessionId()) return
    activeKey = options.key()
    baseline = JSON.parse(JSON.stringify(options.snapshot()))
  }

  const restore = (key: string): boolean => {
    if (!key || key !== activeKey || key !== options.key() || !owner || owner !== getAdminSessionId()) return false
    const raw = readDraft(owner, key)
    if (!raw) return false
    try {
      const draft = JSON.parse(raw)
      const allowed = options.snapshot()
      // 以本次加载的字段为准，忽略过期草稿中的 ID、目录或其他额外字段。
      const changes = Object.entries(draft).filter(([field]) => Object.prototype.hasOwnProperty.call(allowed, field))
      options.apply(Object.assign(allowed, Object.fromEntries(changes)))
      return true
    } catch {
      return false
    }
  }

  const open = async (confirmRestore: () => Promise<boolean>) => {
    markClean()
    const key = activeKey
    if (!hasDraft(key)) return
    // 等待选择期间禁止基线回写，避免慢加载、切换商品或晚到的确认覆盖其他表单。
    activeKey = ''
    const request = revision
    const confirmed = await confirmRestore()
    if (request !== revision || key !== options.key() || owner !== getAdminSessionId()) return
    if (!confirmed) clear(key)
    activeKey = key
    if (confirmed) restore(key)
  }

  watch(options.snapshot, () => {
    if (!activeKey || activeKey !== options.key()) return
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => {
      timer = null
      saveNow()
    }, options.delayMs ?? 800)
  }, { deep: true })

  onBeforeUnmount(() => {
    if (timer) saveNow()
    pause()
  })

  return { open, pause, restore, clear, saveNow, markClean }
}
