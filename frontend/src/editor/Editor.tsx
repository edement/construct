import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { ReactFlow, useReactFlow, applyNodeChanges, type NodeProps } from '@xyflow/react'
import { Connections, type Draft } from './Connections'
import { BlockSettings, Dialog, TemplateForm } from './Dialogs'
import { anchorAt, freePosition, newProject, reaches, size, type Block, type Project, type RunResult, type Template, type Wire } from './model'
import { desktop } from './desktop'

type Menu =
  | { kind: 'block'; x: number; y: number; block: Block }
  | { kind: 'wire'; x: number; y: number; wire: Wire }
  | { kind: 'confirm'; x: number; y: number; wire: Wire; choices: string[] }

function BlockView({ data, selected }: NodeProps<Block>) {
  return <div className={`block${selected ? ' selected' : ''}${data.error ? ' invalid' : ''}`} title={data.error || data.template.title}>
    <span>{data.template.title}</span>
    <small>{data.error ? 'Ошибка обработки' : data.template.operation === 'python' ? 'Python' : `Входы ${data.template.inputs.length} · Выходы ${data.template.outputs.length}`}</small>
  </div>
}

const nodeTypes = { block: BlockView }

export function Editor() {
  const [project, setProject] = useState(newProject)
  const [templates, setTemplates] = useState<Template[]>([])
  const [menu, setMenu] = useState<Menu>()
  const [draft, setDraft] = useState<Draft>()
  const [configuration, setConfiguration] = useState<Block>()
  const [templateForm, setTemplateForm] = useState<{ template?: Template }>()
  const [projects, setProjects] = useState<{ id: string; title: string }[]>()
  const [result, setResult] = useState<RunResult>()
  const [showResult, setShowResult] = useState(false)
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState('')
  const [dirty, setDirty] = useState(false)
  const board = useRef<HTMLDivElement>(null)
  const flow = useReactFlow<Block>()
  const { blocks, wires } = project

  useEffect(() => {
    desktop.templates().then(setTemplates).catch(reason => setStatus(String(reason)))
  }, [])

  function cancelConnection() {
    setMenu(undefined)
    setDraft(undefined)
  }

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      cancelConnection()
      setConfiguration(undefined)
      setTemplateForm(undefined)
      setProjects(undefined)
      setShowResult(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  function add(template: Template) {
    const area = board.current?.getBoundingClientRect()
    if (!area) return
    const center = flow.screenToFlowPosition({ x: area.left + area.width / 2, y: area.top + area.height / 2 })
    const position = freePosition({ x: center.x - size.width / 2, y: center.y - size.height / 2 }, blocks)
    const block: Block = {
      id: crypto.randomUUID(), type: 'block', position,
      width: size.width, height: size.height, data: { template, params: { ...template.defaults } },
    }
    setProject(current => ({ ...current, blocks: [...current.blocks, block] }))
    setDirty(true)
    const screen = flow.flowToScreenPosition(position)
    if (screen.x < area.left || screen.y < area.top ||
        screen.x + size.width * flow.getZoom() > area.right || screen.y + size.height * flow.getZoom() > area.bottom) {
      void flow.setCenter(position.x + size.width / 2, position.y + size.height / 2, { zoom: flow.getZoom(), duration: 160 })
    }
    cancelConnection()
  }

  function startLink(block: Block, output: string, x: number, y: number) {
    const cursor = flow.screenToFlowPosition({ x, y })
    setDraft({ from: block.id, output, cursor, start: anchorAt(block, cursor) })
    setMenu(undefined)
    setStatus('')
  }

  function targetLink(event: MouseEvent, block: Block) {
    if (!draft || menu?.kind === 'confirm') return
    const choices = block.data.template.inputs.filter(input => !wires.some(wire => wire.to === block.id && wire.input === input))
    if (!choices.length || reaches(wires, block.id, draft.from)) {
      setStatus(choices.length ? 'Связь образует цикл.' : 'У блока нет свободного входа.')
      return
    }
    const end = anchorAt(block, flow.screenToFlowPosition({ x: event.clientX, y: event.clientY }))
    const wire = { id: crypto.randomUUID(), from: draft.from, output: draft.output, to: block.id, input: choices[0], start: draft.start, end }
    setMenu({ kind: 'confirm', x: event.clientX, y: event.clientY, wire, choices })
  }

  function deleteBlock(id: string) {
    setProject(current => ({
      ...current,
      blocks: current.blocks.filter(block => block.id !== id),
      wires: current.wires.filter(wire => wire.from !== id && wire.to !== id),
    }))
    setDirty(true)
    cancelConnection()
  }

  async function save() {
    if (!project.title.trim()) { setStatus('Введите название схемы.'); return }
    try {
      await desktop.saveProject(project)
      setDirty(false)
      setStatus('Схема сохранена')
    } catch (reason) { setStatus(String(reason)) }
  }

  async function run() {
    cancelConnection()
    setBusy(true)
    setStatus('Обработка…')
    try {
      const out = await desktop.run(project)
      setResult(out)
      setShowResult(true)
      setProject(current => ({ ...current, blocks: current.blocks.map(block => ({
        ...block, data: { ...block.data, error: out.errors[block.id] },
      })) }))
      setStatus(Object.keys(out.errors).length ? 'Обработка завершилась с ошибками' : 'Обработка завершена')
    } catch (reason) { setStatus(String(reason)) }
    finally { setBusy(false) }
  }

  function replaceProject(next: Project) {
    setProject(next)
    setDirty(false)
    setResult(undefined)
    cancelConnection()
    setProjects(undefined)
    setStatus('')
    void flow.setViewport({ x: 0, y: 0, zoom: 1 })
    if (next.blocks.length) requestAnimationFrame(() => { void flow.fitView({ padding: .2, maxZoom: 1 }) })
  }

  const confirmDiscard = () => !dirty || window.confirm('Схема содержит несохранённые изменения. Продолжить?')

  return <main className="workspace">
    <section className="work-area">
      <header className="toolbar">
        <input aria-label="Название схемы" className="project-title" value={project.title} onChange={event => {
          setProject(current => ({ ...current, title: event.target.value }))
          setDirty(true)
        }} />
        <div className="toolbar-actions">
          <button disabled={busy} onClick={() => { if (confirmDiscard()) replaceProject(newProject()) }}>Новая</button>
          <button disabled={busy} onClick={async () => {
            try { setProjects(await desktop.projects()) }
            catch (reason) { setStatus(String(reason)) }
          }}>Открыть</button>
          <button onClick={() => void save()}>Сохранить</button>
          {result && <button onClick={() => setShowResult(true)}>Результат</button>}
          <button className="primary" onClick={() => void run()} disabled={busy || !blocks.length}>Запустить</button>
          {busy && <button onClick={() => { void desktop.cancelRun().catch(reason => setStatus(String(reason))) }}>Отменить</button>}
        </div>
      </header>
      <div className="board" ref={board}
        onMouseMove={event => {
          if (draft && !menu) setDraft({ ...draft, cursor: flow.screenToFlowPosition({ x: event.clientX, y: event.clientY }) })
        }}
        onContextMenu={event => event.preventDefault()}>
        <ReactFlow nodes={blocks} nodeTypes={nodeTypes} panOnDrag={[1]} zoomOnScroll={false}
          zoomOnDoubleClick={false} preventScrolling nodesDraggable={!draft} nodesConnectable={false}
          minZoom={.25} maxZoom={1.5} deleteKeyCode={null}
          onNodesChange={changes => {
            const allowed = changes.filter(change => change.type !== 'remove')
            setProject(current => ({ ...current, blocks: applyNodeChanges(allowed, current.blocks) }))
          }}
          onNodeDragStart={() => setMenu(undefined)}
          onNodeDragStop={(_, block) => {
            setProject(current => ({ ...current, blocks: current.blocks.map(item => item.id === block.id
              ? { ...item, position: freePosition(block.position, current.blocks, block.id) } : item) }))
            setDirty(true)
          }}
          onNodeClick={targetLink}
          onNodeDoubleClick={(_, block) => { if (!draft) setConfiguration(block) }}
          onNodeContextMenu={(event, block) => {
            event.preventDefault()
            cancelConnection()
            setMenu({ kind: 'block', x: event.clientX, y: event.clientY, block })
          }}
          onPaneClick={cancelConnection}
          onPaneContextMenu={event => { event.preventDefault(); cancelConnection() }}>
          <Connections blocks={blocks} wires={wires} draft={draft} pending={menu?.kind === 'confirm' ? menu.wire : undefined}
            onMenu={(wire, event) => {
              event.preventDefault()
              event.stopPropagation()
              cancelConnection()
              setMenu({ kind: 'wire', x: event.clientX, y: event.clientY, wire })
            }} />
        </ReactFlow>
        {!blocks.length && <div className="empty-board">Выберите блок в банке, чтобы начать схему.</div>}
      </div>
      <footer className="status" role="status">{status || (draft ? 'Выберите блок для подключения. Esc — отмена.' : 'Удерживайте колёсико, чтобы перемещаться по доске.')}</footer>
    </section>
    <aside className="bank">
      <header><h2>Банк блоков</h2><button onClick={() => setTemplateForm({})}>Создать блок</button></header>
      <ul>{templates.map(template => <li key={template.id}>
        <button className="template" onClick={() => add(template)}>{template.title}</button>
        {template.operation === 'python' && <button aria-label={`Изменить ${template.title}`} title="Изменить шаблон"
          onClick={() => setTemplateForm({ template })}>✎</button>}
      </li>)}</ul>
    </aside>
    {menu && <div className="menu" style={{ left: Math.max(8, Math.min(menu.x, window.innerWidth - 230)), top: Math.max(8, Math.min(menu.y, window.innerHeight - 190)) }}>
      {menu.kind === 'block' && <>
        {menu.block.data.template.outputs.map(output => <button key={output} onClick={() => startLink(menu.block, output, menu.x, menu.y)}>
          Добавить вывод{menu.block.data.template.outputs.length > 1 ? ` · ${output}` : ''}
        </button>)}
        <button onClick={() => { setConfiguration(menu.block); cancelConnection() }}>Настроить</button>
        <button onClick={() => deleteBlock(menu.block.id)}>Удалить блок</button>
      </>}
      {menu.kind === 'wire' && <button onClick={() => {
        setProject(current => ({ ...current, wires: current.wires.filter(wire => wire.id !== menu.wire.id) }))
        setDirty(true)
        cancelConnection()
      }}>Удалить связь</button>}
      {menu.kind === 'confirm' && <>
        <p>Подключить вывод?</p>
        {menu.choices.length > 1 && <select aria-label="Вход блока" value={menu.wire.input}
          onChange={event => setMenu({ ...menu, wire: { ...menu.wire, input: event.target.value } })}>
          {menu.choices.map(input => <option key={input}>{input}</option>)}
        </select>}
        <div className="line"><button className="primary" onClick={() => {
          setProject(current => ({ ...current, wires: [...current.wires, menu.wire] }))
          setDirty(true)
          cancelConnection()
        }}>Да</button><button onClick={cancelConnection}>Нет</button></div>
      </>}
    </div>}
    {configuration && <Dialog title={configuration.data.template.title} onClose={() => setConfiguration(undefined)}>
      <BlockSettings block={configuration} chooseFile={desktop.chooseFile} onSave={params => {
        setProject(current => ({ ...current, blocks: current.blocks.map(block => block.id === configuration.id
          ? { ...block, data: { ...block.data, params } } : block) }))
        setDirty(true)
        setConfiguration(undefined)
      }} />
    </Dialog>}
    {templateForm && <Dialog title={templateForm.template ? 'Изменить шаблон' : 'Создать Python-блок'} onClose={() => setTemplateForm(undefined)}>
      <TemplateForm template={templateForm.template} onSave={async template => {
        await desktop.saveTemplate(template)
        setTemplates(await desktop.templates())
        setTemplateForm(undefined)
      }} onTest={desktop.test} />
    </Dialog>}
    {projects && <Dialog title="Открыть схему" onClose={() => setProjects(undefined)}>
      {projects.length === 0 && <p>Сохранённых схем пока нет.</p>}
      {projects.map(item => <button className="project-choice" key={item.id} onClick={async () => {
        if (!confirmDiscard()) return
        try { replaceProject(await desktop.openProject(item.id)) }
        catch (reason) { setStatus(String(reason)); setProjects(undefined) }
      }}>{item.title}</button>)}
    </Dialog>}
    {showResult && result && <Dialog title="Результат обработки" onClose={() => setShowResult(false)}>
      {Object.entries({ ...result.outputs, ...result.errors }).map(([id, value]) => <section key={id}>
        <h3>{blocks.find(block => block.id === id)?.data.template.title ?? id}</h3>
        <pre>{typeof value === 'string' ? value : JSON.stringify(value, null, 2)}</pre>
      </section>)}
      {Object.entries(result.warnings).map(([id, message]) => <p key={id}>{blocks.find(block => block.id === id)?.data.template.title}: {message}</p>)}
    </Dialog>}
  </main>
}
