import { api } from './client'
import { currentAdminToken } from '../utils/memberView'
import { simulationKeyPattern, type SimulationAction, type SimulationPreview } from '../../../shared/avanfinitySimulation'

export function simulationSession(key: string) {
  const stored = () => currentAdminToken()?.trim()
  const token = stored()
  if (!simulationKeyPattern.test(key) || !token) return null
  const current = () => stored() === token
  const root = '/admin/avanfinity/simulation'
  const options = { headers: { Authorization: 'Bearer ' + token }, sensitiveBody: true, silentBusinessError: true }

  async function request(command?: { action: Exclude<SimulationAction, 'reconcile'>; version: number }): Promise<SimulationPreview> {
    if (!current()) throw new Error('session')
    const res = command
      ? await api.post(root + '/advance', { ...command, checkout_key: key }, options)
      : await api.get(root + '/orders/' + key, options)
    const result = res.data.data as SimulationPreview
    if (!current() || result?.mode !== 'mock' || !result.order_no?.startsWith('AVSIM-')) throw new Error('invalid preview')
    return result
  }
  return { current, request }
}
