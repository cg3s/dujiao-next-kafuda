import { createApp, nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import VirtualCards from './VirtualCards.vue'
import i18n from '@/i18n'

const requests = vi.hoisted(() => ({get:vi.fn(),put:vi.fn(),post:vi.fn()}))
vi.mock('@/api/client', () => ({api:requests}))
vi.mock('vue-router', () => ({useRoute:()=>({meta:{vcard:'settings'}})}))
vi.mock('@/stores/auth', () => ({useAdminAuthStore:()=>({hasPermission:()=>true})}))

async function flush() {
  await Promise.resolve()
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('virtual card pilot settings', () => {
  it('requires a pilot audience and explicit confirmation before changing the simulation switch',async()=>{
    const settings = {version:0,enabled:false,paused:false,public:false,members:'',rate:0,synced_at:0,topup_bps:300,transfer_bps:200}
    requests.get.mockImplementation(async()=>({data:{data:{settings:{...settings}}}}))
    requests.put.mockImplementation(async(_path:string,next:typeof settings)=>{Object.assign(settings,next);settings.version++})
    const host = document.createElement('div')
    const app = createApp(VirtualCards)
    document.body.appendChild(host)
    app.use(i18n).mount(host)
    try {
      await flush()
      const toggle = () => host.querySelector<HTMLButtonElement>('[role="switch"]')!
      expect(toggle().disabled).toBe(true)
      const members=host.querySelector<HTMLInputElement>('input[maxlength="4096"]')!
      members.value='8'
      members.dispatchEvent(new Event('input',{bubbles:true}))
      await flush()
      expect(toggle().disabled).toBe(false)
      const confirm=()=>Array.from(host.querySelectorAll('button')).find(b=>b.textContent?.trim()===i18n.global.t('vcard.confirm'))!
      toggle().click()
      await flush()
      expect(requests.put).not.toHaveBeenCalled()
      confirm().click()
      await flush()
      expect(requests.put).toHaveBeenCalledWith('/admin/vcards/settings',expect.objectContaining({enabled:true,members:'8',public:false}))
      expect(toggle().getAttribute('aria-checked')).toBe('true')
      toggle().click()
      await flush()
      confirm().click()
      await flush()
      expect(settings.enabled).toBe(false)
      expect(requests.post).not.toHaveBeenCalled()
    } finally { app.unmount(); host.remove() }
  })
})
