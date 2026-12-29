import { size, type Anchor, type Block, type Point, type Wire } from './model'

export type Camera = Point & { zoom: number }

export const initialCamera: Camera = { x: 0, y: 0, zoom: 1 }
export const clampZoom = (zoom: number) => Math.min(1.5, Math.max(.25, zoom))
export const snap = (value: number, ratio: number) => Math.round(value * ratio) / ratio

export function worldPoint(point: Point, camera: Camera): Point {
  return { x: (point.x - camera.x) / camera.zoom, y: (point.y - camera.y) / camera.zoom }
}

export function screenPoint(point: Point, camera: Camera): Point {
  return { x: point.x * camera.zoom + camera.x, y: point.y * camera.zoom + camera.y }
}

export function zoomCamera(camera: Camera, point: Point, zoom: number): Camera {
  const world = worldPoint(point, camera)
  return { x: point.x - world.x * zoom, y: point.y - world.y * zoom, zoom }
}

export function fitCamera(blocks: Block[], width: number, height: number): Camera {
  if (!blocks.length || !width || !height) return initialCamera
  let left = Infinity, top = Infinity, right = -Infinity, bottom = -Infinity
  for (const { position: { x, y } } of blocks) {
    left = Math.min(left, x)
    top = Math.min(top, y)
    right = Math.max(right, x + size.width)
    bottom = Math.max(bottom, y + size.height)
  }
  const zoom = Math.min(1, clampZoom(Math.min(width * .8 / (right - left), height * .8 / (bottom - top))))
  return { zoom, x: (width - (left + right) * zoom) / 2, y: (height - (top + bottom) * zoom) / 2 }
}

export function blockAt(blocks: Block[], point: Point): Block | undefined {
  for (let index = blocks.length - 1; index >= 0; index--) {
    const block = blocks[index]
    const { x, y } = block.position
    if (point.x >= x && point.y >= y && point.x <= x + size.width && point.y <= y + size.height) return block
  }
}

const direction: Record<Anchor['side'], Point> = {
  left: { x: -1, y: 0 }, right: { x: 1, y: 0 },
  top: { x: 0, y: -1 }, bottom: { x: 0, y: 1 },
}

export function portPoint(block: Block, anchor: Anchor): Point {
  const { x, y } = block.position
  const { width, height } = size
  switch (anchor.side) {
    case 'top': return { x: x + width * anchor.offset, y }
    case 'bottom': return { x: x + width * anchor.offset, y: y + height }
    case 'left': return { x, y: y + height * anchor.offset }
    case 'right': return { x: x + width, y: y + height * anchor.offset }
  }
}

type Curve = { path: Path2D; start: Point; direction: Point }

export function connection(start: Point, end: Point, from: Anchor['side'], to?: Anchor['side']): Curve {
  const out = direction[from]
  const incoming = to ? direction[to] : { x: 0, y: 0 }
  const distance = Math.min(180, Math.max(12, Math.hypot(end.x - start.x, end.y - start.y) * .38))
  const path = new Path2D()
  path.moveTo(start.x, start.y)
  path.bezierCurveTo(start.x + out.x * distance, start.y + out.y * distance,
    end.x + incoming.x * distance, end.y + incoming.y * distance, end.x, end.y)
  return { path, start, direction: out }
}

export function wireCurve(wire: Wire, blocks: Map<string, Block>): Curve | undefined {
  const from = blocks.get(wire.from)
  const to = blocks.get(wire.to)
  if (from && to) return connection(portPoint(from, wire.start), portPoint(to, wire.end), wire.start.side, wire.end.side)
}
