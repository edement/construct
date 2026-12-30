import { useEffect, useImperativeHandle, useLayoutEffect, useRef, type PointerEvent, type Ref } from 'react'
import { blockAt, clampZoom, fitCamera, initialCamera, screenPoint, snap, wireCurve, worldPoint, zoomCamera, type Camera } from './boardGeometry'
import { paintBoard, readBoardTheme } from './boardPaint'
import { freePosition, size, type Block, type Draft, type Point, type Wire } from './model'

export type BoardHandle = {
  placeBlock: (blocks: Block[]) => Point | undefined
  fit: (blocks: Block[]) => void
  blockAtClient: (point: Point) => Block | undefined
}

export type BoardPointer = { client: Point; world: Point }

type Props = {
  ref: Ref<BoardHandle>
  blocks: Block[]
  wires: Wire[]
  draft?: Draft
  pending?: Wire
  onGestureStart: () => void
  onEmpty: () => void
  onConnect: (point: BoardPointer, block: Block) => void
  onEditBlock: (block: Block) => void
  onBlockMenu: (point: BoardPointer, block: Block) => void
  onWireMenu: (point: Point, wire: Wire) => void
  onMoveBlock: (id: string, position: Point) => void
}

type Gesture = {
  id: number
  button: number
  screen: Point
  world: Point
  camera: Camera
  block?: Block
  wire?: Wire
  moved: boolean
}

export function Board(props: Props) {
  const { ref, blocks } = props
  const canvas = useRef<HTMLCanvasElement>(null)
  const context = useRef<CanvasRenderingContext2D>(null)
  const latest = useRef(props)
  const camera = useRef(initialCamera)
  const pendingFrame = useRef(0)
  const theme = useRef<ReturnType<typeof readBoardTheme>>(null)
  const gesture = useRef<Gesture>(undefined)
  const preview = useRef<{ id: string; position: Point }>(undefined)
  const selected = useRef<string>(undefined)
  const dropTarget = useRef<string>(undefined)
  const draftCursor = useRef<Point>(undefined)
  const lastClick = useRef<{ id: string; time: number; point: Point }>(undefined)

  function displayCamera() {
    const ratio = window.devicePixelRatio || 1
    const view = camera.current
    return { ...view, x: snap(view.x, ratio), y: snap(view.y, ratio) }
  }

  function schedulePaint() {
    if (pendingFrame.current) return
    pendingFrame.current = requestAnimationFrame(() => {
      pendingFrame.current = 0
      const element = canvas.current
      const ctx = context.current
      if (!element || !ctx) return
      const ratio = window.devicePixelRatio || 1
      const width = Math.round(element.clientWidth * ratio)
      const height = Math.round(element.clientHeight * ratio)
      if (!width || !height) return
      if (element.width !== width) element.width = width
      if (element.height !== height) element.height = height
      const current = latest.current
      const drag = preview.current
      const active = drag && current.blocks.find(block => block.id === drag.id)
      const visibleBlocks = drag && active
        ? [...current.blocks.filter(block => block.id !== drag.id), { ...active, position: drag.position }]
        : current.blocks
      const view = displayCamera()
      theme.current ??= readBoardTheme(element)
      paintBoard(ctx, {
        camera: view, ratio, blocks: visibleBlocks, wires: current.wires,
        draft: current.draft, pending: current.pending, selected: selected.current,
        dropTarget: dropTarget.current,
        cursor: draftCursor.current && worldPoint(draftCursor.current, view), theme: theme.current,
      })
    })
  }

  useLayoutEffect(() => {
    if (latest.current.draft !== props.draft && !props.draft) draftCursor.current = undefined
    latest.current = props
    schedulePaint()
  })

  useEffect(() => {
    const element = canvas.current!
    // Alpha is disabled so the backing store never retains a transparent frame.
    context.current = element.getContext('2d', { alpha: false })
    const observer = new ResizeObserver(schedulePaint)
    observer.observe(element)
    const styleObserver = new MutationObserver(() => {
      theme.current = null
      schedulePaint()
    })
    styleObserver.observe(document.head, { subtree: true, childList: true, characterData: true })
    const wheel = (event: WheelEvent) => {
      event.preventDefault()
      if (gesture.current) return
      const rect = element.getBoundingClientRect()
      const pointer = { x: event.clientX - rect.left, y: event.clientY - rect.top }
      const view = displayCamera()
      const delta = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? element.clientHeight : 1)
      camera.current = zoomCamera(view, pointer, clampZoom(view.zoom * Math.exp(-delta * .0014)))
      if (latest.current.draft) draftCursor.current = pointer
      schedulePaint()
    }
    element.addEventListener('wheel', wheel, { passive: false })
    window.addEventListener('resize', schedulePaint)
    schedulePaint()
    return () => {
      observer.disconnect()
      styleObserver.disconnect()
      element.removeEventListener('wheel', wheel)
      window.removeEventListener('resize', schedulePaint)
      cancelAnimationFrame(pendingFrame.current)
      pendingFrame.current = 0
      context.current = null
    }
  }, [])

  useImperativeHandle(ref, () => ({
    blockAtClient: hitBlockAtClient,
    placeBlock(items) {
      const element = canvas.current
      if (!element) return
      const width = element.clientWidth
      const height = element.clientHeight
      const view = displayCamera()
      const center = worldPoint({ x: width / 2, y: height / 2 }, view)
      const position = freePosition({ x: center.x - size.width / 2, y: center.y - size.height / 2 }, items)
      const screen = screenPoint(position, view)
      if (screen.x < 0 || screen.y < 0 || screen.x + size.width * view.zoom > width ||
        screen.y + size.height * view.zoom > height) {
        camera.current = {
          ...view, x: width / 2 - (position.x + size.width / 2) * view.zoom,
          y: height / 2 - (position.y + size.height / 2) * view.zoom,
        }
        schedulePaint()
      }
      return position
    },
    fit(items) {
      const element = canvas.current
      if (!element) return
      camera.current = fitCamera(items, element.clientWidth, element.clientHeight)
      selected.current = undefined
      preview.current = undefined
      gesture.current = undefined
      lastClick.current = undefined
      schedulePaint()
    },
  }), [])

  function hitBlockAtClient(point: Point) {
    const rect = canvas.current?.getBoundingClientRect()
    if (!rect || point.x < rect.left || point.x >= rect.right || point.y < rect.top || point.y >= rect.bottom) return
    const local = { x: point.x - rect.left, y: point.y - rect.top }
    return blockAt(latest.current.blocks, worldPoint(local, displayCamera()))
  }

  function pointer(event: PointerEvent<HTMLCanvasElement>) {
    const rect = event.currentTarget.getBoundingClientRect()
    return { x: event.clientX - rect.left, y: event.clientY - rect.top }
  }

  function hitWire(point: Point) {
    const ctx = context.current
    if (!ctx) return
    const current = latest.current
    const byID = new Map(current.blocks.map(block => [block.id, block]))
    ctx.save()
    ctx.resetTransform()
    ctx.lineWidth = Math.max(6, 12 / camera.current.zoom)
    const hit = [...current.wires].reverse().find(wire => {
      const curve = wireCurve(wire, byID)
      return curve && ctx.isPointInStroke(curve.path, point.x, point.y)
    })
    ctx.restore()
    return hit
  }

  function down(event: PointerEvent<HTMLCanvasElement>) {
    if (gesture.current || event.button > 2) return
    event.preventDefault()
    event.currentTarget.focus({ preventScroll: true })
    const screen = pointer(event)
    const view = displayCamera()
    const world = worldPoint(screen, view)
    const block = blockAt(blocks, world)
    gesture.current = {
      id: event.pointerId, button: event.button, screen, world, camera: view,
      block, wire: block ? undefined : hitWire(world), moved: false,
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function move(event: PointerEvent<HTMLCanvasElement>) {
    const screen = pointer(event)
    if (props.draft && !props.pending) {
      draftCursor.current = screen
      schedulePaint()
    }
    const current = gesture.current
    if (!current) {
      const hovered = blockAt(blocks, worldPoint(screen, displayCamera()))
      event.currentTarget.style.cursor = props.draft ? 'crosshair' : hovered ? 'grab' : 'default'
      event.currentTarget.title = hovered?.data.error ?? ''
      return
    }
    if (current.id !== event.pointerId) return
    const dx = screen.x - current.screen.x
    const dy = screen.y - current.screen.y
    if (!current.moved) {
      if (Math.hypot(dx, dy) < 3) return
      current.moved = true
      lastClick.current = undefined
      if (!props.draft) props.onGestureStart()
    }
    if (props.draft) return
    if (current.block && current.button === 0) {
      selected.current = current.block.id
      preview.current = { id: current.block.id, position: {
        x: current.block.position.x + dx / current.camera.zoom,
        y: current.block.position.y + dy / current.camera.zoom,
      } }
    } else if (!current.block && !current.wire) {
      camera.current = { ...current.camera, x: current.camera.x + dx, y: current.camera.y + dy }
    } else return
    event.currentTarget.style.cursor = 'grabbing'
    schedulePaint()
  }

  function end(event: PointerEvent<HTMLCanvasElement>, canceled = false) {
    const current = gesture.current
    if (!current || current.id !== event.pointerId) return
    if (!canceled && current.moved) move(event)
    const dragged = preview.current
    gesture.current = undefined
    preview.current = undefined
    event.currentTarget.style.cursor = props.draft ? 'crosshair' : 'default'
    schedulePaint()
    if (canceled) return
    if (dragged) { props.onMoveBlock(dragged.id, dragged.position); return }
    if (current.moved) return
    const client = { x: event.clientX, y: event.clientY }
    if (current.button === 2) {
      if (current.block) props.onBlockMenu({ client, world: current.world }, current.block)
      else if (current.wire) props.onWireMenu(client, current.wire)
      else props.onEmpty()
      return
    }
    if (current.button !== 0) return
    const block = current.block
    if (!block) { selected.current = undefined; props.onEmpty(); return }
    if (props.draft) { props.onConnect({ client, world: current.world }, block); return }
    selected.current = block.id
    const previous = lastClick.current
    if (previous?.id === block.id && event.timeStamp - previous.time < 450 &&
      Math.hypot(client.x - previous.point.x, client.y - previous.point.y) < 6) {
      lastClick.current = undefined
      props.onEditBlock(block)
    } else {
      lastClick.current = { id: block.id, time: event.timeStamp, point: client }
      props.onEmpty()
    }
  }

  return <div className="board">
    <canvas className="board-canvas" id="workflow-board" data-file-drop-target ref={canvas} tabIndex={0} aria-label="Рабочая доска"
      onContextMenu={event => event.preventDefault()} onAuxClick={event => event.preventDefault()}
      onDragOver={event => {
        const block = event.dataTransfer.types.includes('Files') &&
          hitBlockAtClient({ x: event.clientX, y: event.clientY })
        const next = block && block.data.template.operation === 'csv' ? block.id : undefined
        if (dropTarget.current !== next) {
          dropTarget.current = next
          schedulePaint()
        }
      }}
      onDragLeave={() => { dropTarget.current = undefined; schedulePaint() }}
      onDrop={() => { dropTarget.current = undefined; schedulePaint() }}
      onPointerDown={down} onPointerMove={move} onPointerUp={event => end(event)}
      onPointerCancel={event => end(event, true)} onLostPointerCapture={event => end(event, true)}
      onKeyDown={event => {
        if (props.draft || !blocks.length) return
        if (event.key.startsWith('Arrow')) {
          event.preventDefault()
          const index = blocks.findIndex(block => block.id === selected.current)
          const next = index < 0 ? 0 : (index + (event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 1) + blocks.length) % blocks.length
          const block = blocks[next]
          selected.current = block.id
          const view = displayCamera()
          const point = screenPoint(block.position, view)
          const { clientWidth: width, clientHeight: height } = event.currentTarget
          if (point.x < 0 || point.y < 0 || point.x + size.width * view.zoom > width ||
            point.y + size.height * view.zoom > height) camera.current = fitCamera([block], width, height)
          schedulePaint()
        } else if (event.key === 'Enter') {
          const block = blocks.find(item => item.id === selected.current)
          if (block) props.onEditBlock(block)
        }
      }} />
    {!blocks.length && <div className="empty-board">Выберите блок в банке, чтобы начать схему.</div>}
  </div>
}
