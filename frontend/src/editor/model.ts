export type Point = { x: number; y: number }

export type Template = {
  id: string
  version: number
  title: string
  operation: string
  inputs: string[]
  outputs: string[]
  defaults: Record<string, string>
  code?: string
}

export type Block = {
  id: string
  type: 'block'
  position: Point
  width: number
  height: number
  data: { template: Template; params: Record<string, string>; error?: string }
}

export type Anchor = { side: 'left' | 'right' | 'top' | 'bottom'; offset: number }
export type Draft = { from: string; output: string; start: Anchor; cursor: Point }
export type Wire = {
  id: string
  from: string
  output: string
  to: string
  input: string
  start: Anchor
  end: Anchor
}
export type Project = { id: string; title: string; blocks: Block[]; wires: Wire[] }
export type RunResult = {
  outputs: Record<string, unknown>
  errors: Record<string, string>
  warnings: Record<string, string>
}

export function newProject(): Project {
  return { id: crypto.randomUUID(), title: 'Новая схема', blocks: [], wires: [] }
}

export const size = { width: 184, height: 64 }
const gap = 8

export function freePosition(target: Point, blocks: Block[], exclude?: string): Point {
  const obstacles = blocks.filter(block => block.id !== exclude).map(block => block.position)
  const free = (x: number, y: number) => obstacles.every(p =>
    x + size.width + gap <= p.x || p.x + size.width + gap <= x ||
    y + size.height + gap <= p.y || p.y + size.height + gap <= y,
  )
  if (free(target.x, target.y)) return target

  // The closest valid point lies on an expanded rectangle edge or an edge intersection.
  const xs = new Set([target.x])
  const ys = new Set([target.y])
  for (const p of obstacles) {
    xs.add(p.x - size.width - gap)
    xs.add(p.x + size.width + gap)
    ys.add(p.y - size.height - gap)
    ys.add(p.y + size.height + gap)
  }
  let best = target
  let distance = Infinity
  for (const x of xs) {
    const dx = (x - target.x) ** 2
    if (dx >= distance) continue
    for (const y of ys) {
      const score = dx + (y - target.y) ** 2
      if (score < distance && free(x, y)) {
        best = { x, y }
        distance = score
      }
    }
  }
  return best
}

export function anchorAt(block: Block, point: Point): Anchor {
  const x = point.x - block.position.x
  const y = point.y - block.position.y
  const candidates: [number, Anchor][] = [
    [Math.abs(x), { side: 'left', offset: y / size.height }],
    [Math.abs(size.width - x), { side: 'right', offset: y / size.height }],
    [Math.abs(y), { side: 'top', offset: x / size.width }],
    [Math.abs(size.height - y), { side: 'bottom', offset: x / size.width }],
  ]
  const [, anchor] = candidates.sort((a, b) => a[0] - b[0])[0]
  return { ...anchor, offset: Math.min(.88, Math.max(.12, anchor.offset)) }
}

export function reaches(wires: Wire[], start: string, goal: string): boolean {
  const visited = new Set<string>()
  const pending = [start]
  while (pending.length) {
    const id = pending.pop()!
    if (id === goal) return true
    if (visited.has(id)) continue
    visited.add(id)
    for (const wire of wires) if (wire.from === id) pending.push(wire.to)
  }
  return false
}
