import QRCode from 'qrcode'

interface PlazaStyle {
  brand: string
  inviteOnly: boolean
}

export async function groupPoster(url: string, title: string, lines: string[], caption: string, plaza?: PlazaStyle) {
  const qr = document.createElement('canvas')
  await QRCode.toCanvas(qr, url, { width: 390, margin: 4, errorCorrectionLevel: 'M' })
  const canvas = document.createElement('canvas')
  canvas.width = 960
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error()
  const rows: { line: string; size: number; top: number }[] = []
  let top = plaza ? 160 : 54
  function wrap(value: string, size: number) {
    ctx!.font = '600 ' + size + 'px system-ui, sans-serif'
    let line = ''
    for (const piece of value.match(/[A-Za-z0-9]{1,16}|./gu) ?? []) {
      if (ctx!.measureText(line + piece).width > 812) {
        rows.push({ line, size, top })
        top += size * 1.45
        line = ''
      }
      line += piece
    }
    rows.push({ line, size, top })
    top += size * 1.45 + 16
  }
  wrap(title, 54)
  const panelTop = top + 12
  if (plaza) top = panelTop + 46
  lines.filter(Boolean).forEach(line => wrap(line, 34))
  const qrTop = Math.round(top + 24)
  top += 452
  wrap(caption, 30)
  canvas.height = Math.ceil(top + 42)
  const fill = ctx.createLinearGradient(0, 0, canvas.width, canvas.height)
  if (plaza) {
    fill.addColorStop(0, plaza.inviteOnly ? '#0b3430' : '#3924c8')
    fill.addColorStop(1, plaza.inviteOnly ? '#14836b' : '#9172fe')
  } else {
    fill.addColorStop(0, '#252255')
    fill.addColorStop(0.58, '#3730a3')
    fill.addColorStop(1, '#04756e')
  }
  ctx.fillStyle = fill
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  if (plaza) {
    ctx.fillStyle = '#fff'
    ctx.font = '700 36px system-ui, sans-serif'
    ctx.fillText(plaza.brand, 74, 99, 600)
    ctx.fillStyle = '#deff85'
    for (const [x, y, size] of [[757, 76, 20], [828, 95, 48], [891, 54, 13]] as const) {
      ctx.beginPath()
      ctx.moveTo(x, y - size)
      ctx.quadraticCurveTo(x, y, x + size, y)
      ctx.quadraticCurveTo(x, y, x, y + size)
      ctx.quadraticCurveTo(x, y, x - size, y)
      ctx.quadraticCurveTo(x, y, x, y - size)
      ctx.fill()
    }
    // Coupon with a tear line above the QR code, outside its required quiet zone.
    ctx.fillStyle = '#fff'
    ctx.fillRect(32, panelTop, 896, canvas.height - panelTop - 32)
    ctx.setLineDash([12, 10])
    ctx.strokeStyle = '#d8d7ed'
    ctx.lineWidth = 3
    ctx.beginPath()
    ctx.moveTo(68, qrTop - 10)
    ctx.lineTo(892, qrTop - 10)
    ctx.stroke()
    ctx.fillStyle = fill
    for (const x of [32, 928]) {
      ctx.beginPath()
      ctx.arc(x, qrTop - 10, 24, 0, 2 * Math.PI)
      ctx.fill()
    }
  }
  ctx.drawImage(qr, 285, qrTop)
  ctx.textBaseline = 'top'
  rows.forEach(row => {
    ctx.font = '600 ' + row.size + 'px system-ui, sans-serif'
    ctx.fillStyle = plaza
      ? (row.top < panelTop ? '#deff85' : '#252442')
      : (row.size === 54 ? '#99f6e4' : '#ffffff')
    ctx.textAlign = row.top > qrTop ? 'center' : 'left'
    ctx.fillText(row.line, ctx.textAlign === 'center' ? 480 : 74, row.top)
  })
  const png = canvas.toDataURL('image/png')
  if (!png.startsWith('data:image/png')) throw new Error('PNG export failed')
  return png
}
