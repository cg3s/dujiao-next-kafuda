import QRCode from 'qrcode'

export async function groupPoster(url: string, title: string, lines: string[], caption: string) {
  const qr = document.createElement('canvas')
  await QRCode.toCanvas(qr, url, { width: 390, margin: 4, errorCorrectionLevel: 'M' })
  const canvas = document.createElement('canvas')
  canvas.width = 960
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error()
  const rows: { line: string; size: number; top: number }[] = []
  let top = 54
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
  lines.filter(Boolean).forEach(line => wrap(line, 34))
  const qrTop = top + 24
  top += 452
  wrap(caption, 30)
  canvas.height = Math.ceil(top + 42)
  const fill = ctx.createLinearGradient(0, 0, canvas.width, canvas.height)
  fill.addColorStop(0, '#252255')
  fill.addColorStop(0.58, '#3730a3')
  fill.addColorStop(1, '#04756e')
  ctx.fillStyle = fill
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.drawImage(qr, 285, qrTop)
  ctx.textBaseline = 'top'
  rows.forEach(row => {
    ctx.font = '600 ' + row.size + 'px system-ui, sans-serif'
    ctx.fillStyle = row.size === 54 ? '#99f6e4' : '#ffffff'
    ctx.textAlign = row.top > qrTop ? 'center' : 'left'
    ctx.fillText(row.line, ctx.textAlign === 'center' ? 480 : 74, row.top)
  })
  return canvas.toDataURL('image/png')
}
