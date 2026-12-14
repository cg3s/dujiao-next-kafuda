export type Scene = 'walk' | 'seek' | 'finish'

// The clock controls poses only. It never changes the order's stage.
export const ease = (start: number, end: number, time: number) => {
  const t = Math.max(0, Math.min(1, (time - start) / (end - start)))
  return t * t * (3 - 2 * t)
}

export function journeyFrame(scene: Scene, elapsed: number) {
  if (scene === 'walk') {
    const progress = Math.min(1, elapsed / 5200)
    return { progress, pose: progress, stopped: progress === 1 }
  }
  if (scene === 'finish') {
    const progress = Math.min(1, elapsed / 3400)
    return { progress, pose: progress, stopped: progress === 1 }
  }

  // Once at the last lookout, repeat the gestures without going back to the account node.
  const t = Math.min(1, elapsed / 8400)
  const pose = elapsed < 8400 ? t : 0.19 + ((elapsed - 8400) % 6804) / 8400
  const progress = 0.46 * ease(0, 0.19, t) + 0.25 * ease(0.349, 0.418, t)
    + 0.13 * ease(0.607, 0.68, t) + 0.16 * ease(0.748, 0.839, t)
  return { progress, pose, stopped: false }
}

export function journeyLayout(width: number, radius: number) {
  const span = width / 3
  const compact = span < 190
  const scale = Math.min(compact ? 0.33 : 0.455, span / 310)
  const start = span / 2 + radius
  const account = width / 2 - radius - 3
  const finish = width - span / 2
  const lookout = finish - scale * (compact ? 172 : 226)
  const firstStop = Math.max(account + (lookout - account) * 0.46, width / 2 + radius + 13)
  return { start, account, firstStop: Math.min(firstStop, lookout), lookout, finish, scale, compact }
}

export function journeyPosition(scene: Scene, layout: ReturnType<typeof journeyLayout>, progress: number) {
  const { start, account, firstStop, lookout, finish } = layout
  if (scene === 'walk') return start + (account - start) * progress
  if (scene === 'finish') return lookout + (finish - lookout) * progress
  // Clear the middle icon before the first pause, also on narrow screens.
  return progress <= 0.46
    ? account + (firstStop - account) * progress / 0.46
    : firstStop + (lookout - firstStop) * (progress - 0.46) / 0.54
}
