import { getBezierPath, Position, ViewportPortal, type XYPosition } from '@xyflow/react'
import { size, type Anchor, type Block, type Wire } from './model'

const positions = { top: Position.Top, bottom: Position.Bottom, left: Position.Left, right: Position.Right }

function point(block: Block, anchor: Anchor): XYPosition {
  const { x, y } = block.position
  const { width, height } = size
  switch (anchor.side) {
    case 'top': return { x: x + width * anchor.offset, y }
    case 'bottom': return { x: x + width * anchor.offset, y: y + height }
    case 'left': return { x, y: y + height * anchor.offset }
    case 'right': return { x: x + width, y: y + height * anchor.offset }
  }
}

export type Draft = { from: string; output: string; start: Anchor; cursor: XYPosition }

export function Connections({ blocks, wires, draft, pending, onMenu }: {
  blocks: Block[]
  wires: Wire[]
  draft?: Draft
  pending?: Wire
  onMenu: (wire: Wire, event: React.MouseEvent) => void
}) {
  const byID = new Map(blocks.map(block => [block.id, block]))
  const draw = (wire: Wire, ghost: boolean) => {
    const source = byID.get(wire.from)
    const target = byID.get(wire.to)
    if (!source || !target) return null
    const path = curve(point(source, wire.start), point(target, wire.end), wire.start.side, wire.end.side)
    return <g key={wire.id}>
      <path d={path} className={ghost ? 'wire ghost' : 'wire'} markerStart="url(#wire-arrow)" />
      {!ghost && <path d={path} className="wire-hit" onContextMenu={event => onMenu(wire, event)} />}
    </g>
  }
  const start = draft && byID.get(draft.from)
  return <ViewportPortal>
    <svg className="connections" width="1" height="1" aria-hidden="true">
      <defs>
        <marker id="wire-arrow" markerWidth="9" markerHeight="8" refX="0" refY="4" orient="auto" markerUnits="userSpaceOnUse">
          <path d="M 0 0 L 9 4 L 0 8 Z" fill="#ab91cc" />
        </marker>
      </defs>
      {wires.map(wire => draw(wire, false))}
      {pending && draw(pending, true)}
      {draft && start && !pending && <path
        d={curve(point(start, draft.start), draft.cursor, draft.start.side, 'left')}
        className="wire ghost" markerStart="url(#wire-arrow)" />}
    </svg>
  </ViewportPortal>
}

function curve(source: XYPosition, target: XYPosition, start: Anchor['side'], end: Anchor['side']) {
  return getBezierPath({
    sourceX: source.x, sourceY: source.y, sourcePosition: positions[start],
    targetX: target.x, targetY: target.y, targetPosition: positions[end],
  })[0]
}
