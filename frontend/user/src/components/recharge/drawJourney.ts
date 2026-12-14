import walk from './walk.webp'
import seek from './seek.webp'
import finish from './finish.webp'
import dragon from './dragon.webp'
import { ease, journeyFrame, journeyLayout, journeyPosition, type Scene } from './journey'

// Transparent sheets from the original artwork. Anchor is the feet (the dragon's center)
// in pixels within one cell. Only the current scene needs to be decoded.
const sheets = {
  walk: { url: walk, columns: 10, rows: 8, x: 45, y: 150 },
  seek: { url: seek, columns: 12, rows: 12, x: 51, y: 147 },
  finish: { url: finish, columns: 8, rows: 9, x: 51, y: 162 },
  dragon: { url: dragon, columns: 5, rows: 4, x: 39, y: 57 },
}

async function loadSheet(name: keyof typeof sheets) {
  const sheet = sheets[name]
  const image = new Image()
  image.src = sheet.url
  await image.decode()
  const w = image.naturalWidth / sheet.columns
  const h = image.naturalHeight / sheet.rows
  return (ctx: CanvasRenderingContext2D, pose: number, scale: number) => {
    const frame = Math.round(pose * (sheet.columns * sheet.rows - 1))
    const ratio = scale / 0.75
    ctx.drawImage(image, (frame % sheet.columns) * w, Math.floor(frame / sheet.columns) * h, w, h,
      -sheet.x * ratio, -sheet.y * ratio, w * ratio, h * ratio)
  }
}

export async function loadJourney(scene: Scene) {
  const [actor, drake] = await Promise.all([loadSheet(scene), scene === 'seek' ? loadSheet('dragon') : null])
  return { scene, actor, drake }
}

type Journey = Awaited<ReturnType<typeof loadJourney>>
type Layout = ReturnType<typeof journeyLayout>

const cloud = new Path2D('M-66 11Q-78 -4 -57 -10Q-54 -29 -32 -23C-30 -49 11 -54 22 -28Q50 -32 50 -9Q75 -8 68 11Q63 24 40 23H-46Q-60 22 -66 11Z')
const lining = new Path2D('M-65 8Q-56 17 -43 11Q-31 23 -15 10Q7 23 22 11Q49 18 67 4Q72 25 29 23L-43 23Q-61 22 -65 8Z')
const glint = new Path2D('M-61 -2Q-56 -10 -47 -7Q-47 -21 -31 -18M-25 -27Q-13 -46 9 -33')

function drawCloud(ctx: CanvasRenderingContext2D, x: number, y: number, scale: number, dark: boolean) {
  ctx.save()
  ctx.translate(x, y)
  ctx.scale(scale, scale)
  const gradient = ctx.createLinearGradient(0, -38, 0, 26)
  gradient.addColorStop(0, dark ? '#5f739c' : '#fff')
  gradient.addColorStop(1, dark ? '#253c60' : '#d5e6ff')
  ctx.fillStyle = gradient
  ctx.fill(cloud)
  ctx.fillStyle = ctx.strokeStyle = dark ? '#506684' : '#bbd4f1'
  ctx.lineWidth = 2
  ctx.stroke(cloud)
  ctx.fill(lining)
  ctx.strokeStyle = dark ? '#9ebcea' : '#fff'
  ctx.lineWidth = 3
  ctx.stroke(glint)
  ctx.restore()
}

// Draw behind the clouds, just peeking out between the two flights.
function drawSearch(ctx: CanvasRenderingContext2D, drake: Journey['drake'], layout: Layout,
  time: number, pose: number, dark: boolean) {
  const { account, lookout, compact, scale } = layout
  const size = compact ? 0.63 : 0.85
  const drift = Math.sin(time * 1.75) * 6
  const left = account + (compact ? 53 : 110) * scale + drift * scale
  const right = lookout + (118 - drift) * scale
  const high = (-128 + Math.sin(time * 3) * 3) * scale
  const low = (-98 + Math.cos(time * 2) * 3) * scale

  if (drake) {
    const cross = ease(0.302, 0.364, pose) - ease(0.634, 0.695, pose)
    const peek = ease(0.08, 0.135, pose) - ease(0.163, 0.218, pose)
      + 0.82 * (ease(0.365, 0.406, pose) - ease(0.491, 0.55, pose))
      + 0.74 * (ease(0.708, 0.76, pose) - ease(0.811, 0.884, pose))
    const flight = Math.sin(Math.PI * cross)
    const x = right + (left - right) * cross
    const y = low + (high - low) * cross
    ctx.save()
    ctx.translate(x + size * scale * (12 * Math.sin(time * 3) - (1 - 2 * cross) * 26 * peek),
      y - size * scale * (26 * peek + 36 * flight))
    if (pose > 0.365 && pose < 0.695) ctx.scale(-1, 1)
    drake(ctx, (time * 1.2) % 1, size * scale * (0.58 + 0.13 * peek - 0.12 * flight))
    ctx.restore()
  }
  drawCloud(ctx, left, high, scale * size, dark)
  drawCloud(ctx, right, low, scale * size, dark)
}

function drawVictory(ctx: CanvasRenderingContext2D, pose: number, scale: number, label: string) {
  const pop = ease(0.49, 0.57, pose) * (1 - ease(0.78, 0.92, pose))
  if (!pop) return
  ctx.translate(-98 * scale, -116 * scale)
  ctx.rotate(-0.09)
  ctx.scale(pop * scale, pop * scale)
  ctx.fillStyle = '#182854'
  ctx.fill(new Path2D('M-54 -20L-34 -16L34 -22L53 -18L42 -6L56 7L35 7L47 17L-35 21L-55 15L-39 0Z'))
  ctx.fillStyle = '#ffe08a'
  ctx.font = 'italic 900 32px Arial, sans-serif'
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.fillText(label, 0, 0, 84)
}

export function drawJourney(ctx: CanvasRenderingContext2D, journey: Journey, elapsed: number,
  width: number, height: number, radius: number, dark: boolean, victory: string) {
  const { scene, actor, drake } = journey
  const layout = journeyLayout(width, radius)
  const { scale } = layout
  const { progress, pose, stopped } = journeyFrame(scene, elapsed)
  const x = journeyPosition(scene, layout, progress)
  ctx.clearRect(0, 0, width, height)
  ctx.save()
  ctx.translate(0, height - 5)
  const from = scene === 'walk' ? layout.start : width / 2
  if (scene !== 'finish' && x > from) {
    const line = ctx.createLinearGradient(from, 0, from + width / 3, 0)
    line.addColorStop(0, dark ? '#22cd96' : '#11b77a')
    line.addColorStop(0.56, '#1bc5da')
    line.addColorStop(1, dark ? '#89baff' : '#3b6bf2')
    ctx.fillStyle = line
    ctx.fillRect(from, -1.5, x - from, 3)
  }

  if (scene !== 'walk') {
    const reveal = scene === 'seek' ? ease(0, 800, elapsed) : 1 - ease(0.11, 0.39, pose)
    if (reveal > 0) {
      ctx.globalAlpha = reveal
      drawSearch(ctx, drake, layout, elapsed / 1000, pose, dark)
    }
  }

  ctx.globalAlpha = scene === 'finish' ? 1 - ease(0.84, 1, pose) : ease(0, 160, elapsed)
  ctx.translate(x, 0)
  actor(ctx, pose, scale)
  if (scene === 'finish') drawVictory(ctx, pose, scale, victory)
  ctx.restore()
  return stopped
}
