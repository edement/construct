import { connection, portPoint, wireCurve, type Camera } from './boardGeometry'
import { size, type Block, type Draft, type Point, type Wire } from './model'
import { outputsOf } from './csvModel'

export function readBoardTheme(canvas: HTMLCanvasElement) {
  const styles = getComputedStyle(canvas)
  const color = (name: string) => styles.getPropertyValue(`--board-${name}`).trim()
  return {
    background: color('background'), block: color('block'), border: color('border'),
    selected: color('selected'), error: color('error'), text: color('text'),
    muted: color('muted'), connection: color('connection'), font: styles.fontFamily,
  }
}

type Theme = ReturnType<typeof readBoardTheme>

type Frame = {
  camera: Camera
  ratio: number
  blocks: Block[]
  wires: Wire[]
  selected?: string
  dropTarget?: string
  draft?: Draft
  cursor?: Point
  pending?: Wire
  theme: Theme
}

export function paintBoard(ctx: CanvasRenderingContext2D, frame: Frame) {
  const { camera, ratio, blocks, wires, pending, selected, dropTarget, draft, cursor, theme } = frame
  // Every frame covers the full opaque backing store before drawing the current scene.
  ctx.resetTransform()
  ctx.fillStyle = theme.background
  ctx.fillRect(0, 0, ctx.canvas.width, ctx.canvas.height)
  const scale = ratio * camera.zoom
  ctx.setTransform(scale, 0, 0, scale, camera.x * ratio, camera.y * ratio)

  const byID = new Map(blocks.map(block => [block.id, block]))
  ctx.lineWidth = 1.6
  ctx.strokeStyle = theme.connection
  ctx.fillStyle = theme.connection
  for (const wire of wires) drawWire(ctx, wireCurve(wire, byID))
  if (pending || draft) {
    const source = draft && byID.get(draft.from)
    ctx.save()
    ctx.globalAlpha = .8
    ctx.setLineDash([6, 5])
    drawWire(ctx, pending ? wireCurve(pending, byID) : source && draft ?
      connection(portPoint(source, draft.start), cursor ?? draft.cursor, draft.start.side) : undefined)
    ctx.restore()
  }

  const right = (ctx.canvas.width / ratio - camera.x) / camera.zoom
  const bottom = (ctx.canvas.height / ratio - camera.y) / camera.zoom
  const left = -camera.x / camera.zoom
  const top = -camera.y / camera.zoom
  ctx.lineWidth = 1
  ctx.textBaseline = 'alphabetic'
  for (const block of blocks) {
    const { x, y } = block.position
    if (x + size.width < left || x > right || y + size.height < top || y > bottom) continue
    const { template, error } = block.data
    ctx.beginPath()
    ctx.roundRect(x + .5, y + .5, size.width - 1, size.height - 1, 8)
    ctx.fillStyle = theme.block
    ctx.fill()
    ctx.strokeStyle = block.id === dropTarget ? theme.connection : error ? theme.error : block.id === selected ? theme.selected : theme.border
    ctx.lineWidth = block.id === dropTarget ? 3 : 1
    ctx.stroke()

    ctx.fillStyle = theme.text
    ctx.font = `14px ${theme.font}`
    drawLabel(ctx, template.title, x + 12, y + 29)
    ctx.fillStyle = theme.muted
    ctx.font = `11.5px ${theme.font}`
    const details = error ? 'Ошибка обработки' : template.operation === 'python' ? 'Python'
      : `Входы ${template.inputs.length} · Выходы ${outputsOf(block).length}`
    drawLabel(ctx, details, x + 12, y + 46)
  }
  ctx.resetTransform()
}

function drawLabel(ctx: CanvasRenderingContext2D, text: string, x: number, y: number) {
  const width = size.width - 24
  if (ctx.measureText(text).width <= width) {
    ctx.fillText(text, x, y)
    return
  }
  const characters = Array.from(text)
  let low = 0, high = characters.length
  while (low < high) {
    const middle = Math.ceil((low + high) / 2)
    if (ctx.measureText(characters.slice(0, middle).join('') + '…').width <= width) low = middle
    else high = middle - 1
  }
  ctx.fillText(characters.slice(0, low).join('') + '…', x, y)
}

function drawWire(ctx: CanvasRenderingContext2D, curve: ReturnType<typeof wireCurve>) {
  if (!curve) return
  const { x, y } = curve.start
  const { x: dx, y: dy } = curve.direction
  ctx.stroke(curve.path)
  ctx.beginPath()
  ctx.moveTo(x + 9 * dx, y + 9 * dy)
  ctx.lineTo(x + 4 * dy, y - 4 * dx)
  ctx.lineTo(x - 4 * dy, y + 4 * dx)
  ctx.closePath()
  ctx.fill()
}
