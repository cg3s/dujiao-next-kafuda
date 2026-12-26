import QRCode from 'qrcode'
import type { LotteryArt, LotteryPromotion } from './lotteryPromotion'

// Only use bundled artwork. Remote prize icons can taint the export canvas.
async function loadArt(src: string) {
  const image = new Image(328, 304)
  image.src = src
  await image.decode()
  return image
}

export async function lotteryPoster(data: LotteryPromotion, art: LotteryArt, spotlight = false) {
  const qr = document.createElement('canvas')
  const qrSize = spotlight ? 312 : 288
  const giftImage = loadArt(art.cdk)
  const [gift, coin, coupon, thanks] = await Promise.all([
    giftImage, loadArt(art.wallet_balance), loadArt(art.coupon),
    art.thanks === art.cdk ? giftImage : loadArt(art.thanks),
    QRCode.toCanvas(qr, data.url, { width: qrSize, margin: 4, errorCorrectionLevel: 'M' }),
  ])
  const icons = { wallet_balance: coin, coupon, cdk: gift, thanks }
  const canvas = document.createElement('canvas')
  canvas.width = 1080
  canvas.height = 1500
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('Canvas unavailable')
  ctx.textBaseline = 'middle'
  const font = (size: number, weight: number) => {
    ctx.font = weight + ' ' + size + 'px system-ui, sans-serif'
  }
  const box = (x: number, y: number, w: number, h: number, r: number, fill: string | CanvasGradient) => {
    ctx.fillStyle = fill
    ctx.beginPath()
    ctx.roundRect(x, y, w, h, r)
    ctx.fill()
  }
  const sparkle = (x: number, y: number, size: number, color: string) => {
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.moveTo(x, y - size)
    for (const [dx, dy] of [[size, 0], [0, size], [-size, 0], [0, -size]] as const) {
      ctx.quadraticCurveTo(x, y, x + dx, y + dy)
    }
    ctx.fill()
  }
  // Fit localized names in a fixed card without shrinking long text to a hairline.
  const text = (value: string, x: number, y: number, width: number, size: number, color: string,
    weight = 700, center = false, maxLines = 1) => {
    font(size, weight)
    ctx.textAlign = center ? 'center' : 'left'
    ctx.fillStyle = color
    const lines = ['']
    const copy = value.trim().replace(/\s+/g, ' ')
    const words = copy.match(/[A-Za-z0-9]+[.,!?]?| \p{Script=Han}{2,6}(?= |$)|./gu) ?? []
    for (const part of words) {
      const i = lines.length - 1
      const next = lines[i] + part
      if (!lines[i] || ctx.measureText(next).width <= width) {
        lines[i] = next
      } else if (lines.length < maxLines) {
        lines.push(part.trimStart())
      } else {
        const chars = Array.from(lines[i]!)
        while (chars.length && ctx.measureText(chars.join('') + '…').width > width) chars.pop()
        lines[i] = chars.join('') + '…'
        break
      }
    }
    // Prefer a phrase break in a two-line heading when the second half fits.
    if (spotlight && !center && lines.length === 2) {
      const split = lines[0]!.search(/[，。·,!?][^，。·,!?]*$/u)
      const rest = copy.slice(split + 1).trim()
      if (split > 0 && ctx.measureText(rest).width <= width) {
        lines[0] = copy.slice(0, split + 1)
        lines[1] = rest
      }
    }
    lines.forEach((line, i) => ctx.fillText(line, x, y + i * size * 1.24, width))
    return lines.length
  }

  // Use the same light ticket on both devices, independent of the sender's dark mode.
  const ink = spotlight ? '#1d1d1f' : '#fff'
  const background = ctx.createLinearGradient(0, 0, 1080, 1500)
  background.addColorStop(0, spotlight ? '#e4f6ef' : '#3325b4')
  background.addColorStop(0.5, spotlight ? '#f1f8f5' : '#6259ef')
  background.addColorStop(1, spotlight ? '#b4e7d5' : '#3221a5')
  ctx.fillStyle = background
  ctx.fillRect(0, 0, 1080, 1500)
  const glow = ctx.createRadialGradient(899, 168, 0, 899, 168, 380)
  glow.addColorStop(0, spotlight ? '#a0edd1' : '#bdacff')
  glow.addColorStop(1, spotlight ? '#a0edd100' : '#9493ff00')
  ctx.fillStyle = glow
  ctx.fillRect(0, 0, 1080, 560)
  if (spotlight) {
    ctx.strokeStyle = 'rgba(16,150,107,0.23)'
    ctx.lineWidth = 2
    for (const radius of [211, 248]) {
      ctx.beginPath()
      ctx.ellipse(915, 158, radius, radius * 0.52, -0.64, 0, Math.PI * 2)
      ctx.stroke()
    }
    sparkle(777, 84, 26, '#10966b')
    sparkle(1041, 222, 21, '#fff')
    sparkle(801, 273, 15, '#0b7a56')
  }
  sparkle(83, 72, 25, spotlight ? '#10966b' : '#ffe395')
  sparkle(111, 51, 11, spotlight ? '#0b7a56' : '#fff')
  text(data.brand, 132, 72, 620, 38, ink, 800)
  ctx.drawImage(gift, 742, 24, 328, 304)
  font(65, 900)
  const compact = ctx.measureText(data.title).width > 696
  const titleLines = text(data.title, 62, compact ? 143 : 157, 696, compact ? 55 : 65, ink, 900, false, 2)
  text(data.subtitle, 66, titleLines === 2 ? 266 : 228, 690, compact ? 29 : 32, spotlight ? '#405d55' : '#eeedff', 500, false, 2)

  // A single ticket keeps the QR code and its quiet zone on solid white.
  ctx.save()
  if (spotlight) {
    ctx.shadowColor = 'rgba(8,95,69,0.15)'
    ctx.shadowBlur = 44
    ctx.shadowOffsetY = 16
  }
  box(44, 350, 992, 1106, 52, '#fff')
  ctx.restore()
  const board = ctx.createLinearGradient(44, 350, 1036, 1098)
  board.addColorStop(0, '#bce8d8')
  board.addColorStop(0.48, '#e0f4ed')
  board.addColorStop(1, '#bce8d8')
  box(44, 350, 992, 748, 52, spotlight ? board : '#e4e5ff')
  const centerFill = ctx.createLinearGradient(385, 613, 692, 835)
  centerFill.addColorStop(0, spotlight ? '#10966b' : '#7668ff')
  centerFill.addColorStop(1, spotlight ? '#0b7a56' : '#4334c7')
  data.cells.forEach((cell, index) => {
    const x = 70 + index % 3 * 318
    const y = 374 + Math.floor(index / 3) * 238
    if (cell === null) {
      if (spotlight) box(x, y, 304, 222, 32, '#07583e')
      box(x, y, 304, spotlight ? 214 : 222, 32, centerFill)
      sparkle(x + 132, y + 70, 40, '#ffdc75')
      sparkle(x + 177, y + 45, 18, '#fff')
      sparkle(x + 190, y + 89, 12, '#ffdc75')
      text(data.action, x + 152, y + 148, 276, 46, '#fff', 800, true)
      return
    }
    const highlight = cell?.badge && !cell.soldOut
    box(x, y, 304, 222, 32, highlight ? '#ffca54' : '#fff')
    if (highlight) box(x + 4, y + 4, 296, 214, 28, '#fffbef')
    if (!cell) return
    ctx.globalAlpha = cell.soldOut ? 0.45 : 1
    font(21, 700)
    const badgeWidth = cell.badge ? Math.min(143, ctx.measureText(cell.badge).width + 28) : 0
    if (badgeWidth > 100) ctx.drawImage(icons[cell.type], x + 111, y + 46, 82, 76)
    else ctx.drawImage(icons[cell.type], x + 91, y + 15, 123, 114)
    ctx.globalAlpha = 1
    if (cell.badge) {
      const w = badgeWidth
      box(x + 291 - w, y + 12, w, 38, 19, cell.soldOut ? '#e8e8ef' : '#ffe09a')
      text(cell.badge, x + 291 - w / 2, y + 30, w - 20, 21, cell.soldOut ? '#605d73' : '#874306', 700, true)
    }
    font(32, 700)
    const oneLine = ctx.measureText(cell.label).width <= 272
    const label = spotlight ? (cell.soldOut ? '#656971' : '#1d1d1f') : (cell.soldOut ? '#75738a' : '#242142')
    text(cell.label, x + 152, y + (oneLine ? 162 : 140), 272, 32, label, 700, true, 2)
  })
  ctx.strokeStyle = spotlight ? '#beddd2' : '#d5d5e9'
  ctx.lineWidth = 3
  ctx.setLineDash([12, 11])
  ctx.beginPath()
  ctx.moveTo(84, 1119)
  ctx.lineTo(996, 1119)
  ctx.stroke()
  for (const x of [44, 1036]) {
    ctx.fillStyle = background
    ctx.beginPath()
    ctx.arc(x, 1119, 23, 0, Math.PI * 2)
    ctx.fill()
  }
  text(data.scan, 94, 1221, 590, 56, spotlight ? ink : '#302391', 900)
  text(data.host, 96, 1298, 594, 36, spotlight ? '#0b7a56' : '#4b46b4')
  text(data.note, 96, 1360, 586, 27, spotlight ? '#656971' : '#65637f', 500, false, 2)
  ctx.drawImage(qr, 862 - qrSize / 2, 1284 - qrSize / 2)
  const png = canvas.toDataURL('image/png')
  if (!png.startsWith('data:image/png')) throw new Error('PNG export failed')
  return png
}
