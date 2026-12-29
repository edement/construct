import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { Board, type BoardHandle, type BoardPointer } from './Board'
import { BlockSettings, Dialog, SaveProjectForm, TemplateForm } from './Dialogs'
import { FileMenu } from './FileMenu'
import { anchorAt, freePosition, newProject, reaches, size, type Block, type Draft, type Point, type Project, type RunResult, type Template, type Wire } from './model'
import { desktop } from './desktop'

type Menu =
  | { kind: 'block'; x: number; y: number; world: Point; block: Block }
  | { kind: 'wire'; x: number; y: number; wire: Wire }
  | { kind: 'confirm'; x: number; y: number; wire: Wire; choices: string[] }

export function Editor() {
  const [project, setProject] = useState(newProject)
  const [templates, setTemplates] = useState<Template[]>([])
  const [menu, setMenu] = useState<Menu>()
  const [draft, setDraft] = useState<Draft>()
  const [configuration, setConfiguration] = useState<Block>()
  const [templateForm, setTemplateForm] = useState<{ template?: Template; blockId?: string }>()
  const [saveDialog, setSaveDialog] = useState<'first' | 'copy'>()
  const [saved, setSaved] = useState(false)
  const [saving, setSaving] = useState(false)
  const [projects, setProjects] = useState<{ id: string; title: string }[]>()
  const [result, setResult] = useState<RunResult>()
  const [showResult, setShowResult] = useState(false)
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState('')
  const [dirty, setDirty] = useState(false)
  const board = useRef<BoardHandle>(null)
  const revision = useRef(0)
  const { blocks, wires } = project

  useEffect(() => {
    desktop.templates().then(setTemplates).catch(reason => setStatus(String(reason)))
  }, [])

  function cancelConnection() {
    setMenu(undefined)
    setDraft(undefined)
  }

  const handleKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.ctrlKey && !event.altKey && !event.metaKey && (event.code === 'KeyS' || event.key.toLowerCase() === 's')) {
      event.preventDefault()
      if (!event.repeat && !event.isComposing && !configuration && !templateForm && !projects && !showResult && !saveDialog) {
        requestSave(event.shiftKey)
      }
    } else if (event.key === 'Escape') {
      cancelConnection()
      setConfiguration(undefined)
      setTemplateForm(undefined)
      setProjects(undefined)
      setShowResult(false)
      if (!saving) setSaveDialog(undefined)
    }
  })

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => handleKey(event)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  function markDirty() {
    revision.current++
    setDirty(true)
  }

  function add(template: Template) {
    const position = board.current?.placeBlock(blocks)
    if (!position) return
    const block: Block = {
      id: crypto.randomUUID(), type: 'block', position,
      width: size.width, height: size.height, data: { template, params: { ...template.defaults } },
    }
    setProject(current => ({ ...current, blocks: [...current.blocks, block] }))
    markDirty()
    cancelConnection()
  }

  function startLink(block: Block, output: string, cursor: Point) {
    setDraft({ from: block.id, output, cursor, start: anchorAt(block, cursor) })
    setMenu(undefined)
    setStatus('')
  }

  function targetLink({ client, world }: BoardPointer, block: Block) {
    if (!draft || menu?.kind === 'confirm') return
    const choices = block.data.template.inputs.filter(input => !wires.some(wire => wire.to === block.id && wire.input === input))
    if (!choices.length || reaches(wires, block.id, draft.from)) {
      setStatus(choices.length ? 'Связь образует цикл.' : 'У блока нет свободного входа.')
      return
    }
    const end = anchorAt(block, world)
    const wire = { id: crypto.randomUUID(), from: draft.from, output: draft.output, to: block.id, input: choices[0], start: draft.start, end }
    setMenu({ kind: 'confirm', ...client, wire, choices })
  }

  function deleteBlock(id: string) {
    setProject(current => ({
      ...current,
      blocks: current.blocks.filter(block => block.id !== id),
      wires: current.wires.filter(wire => wire.from !== id && wire.to !== id),
    }))
    markDirty()
    cancelConnection()
  }

  async function persistProject(title: string, copy = false) {
    const snapshot = { ...project, id: copy ? crypto.randomUUID() : project.id, title }
    const savedRevision = revision.current
    setSaving(true)
    try {
      await desktop.saveProject(snapshot)
      setProject(current => ({
        ...current, id: snapshot.id, title: current.title === project.title ? snapshot.title : current.title,
      }))
      setSaved(true)
      if (revision.current === savedRevision) setDirty(false)
      setSaveDialog(undefined)
      setStatus(copy ? 'Схема сохранена как новая' : 'Схема сохранена')
    } finally { setSaving(false) }
  }

  function requestSave(copy: boolean) {
    if (saving || saveDialog) return
    if (copy || !saved || !project.title.trim()) {
      cancelConnection()
      setSaveDialog(copy ? 'copy' : 'first')
    } else {
      void persistProject(project.title.trim()).catch(reason => setStatus(String(reason)))
    }
  }

  function createNew() {
    if (confirmDiscard()) replaceProject(newProject())
  }

  function editBlock(block: Block) {
    if (block.data.template.operation === 'python') {
      setTemplateForm({
        blockId: block.id,
        template: { ...block.data.template, defaults: block.data.params },
      })
    } else {
      setConfiguration(block)
    }
    cancelConnection()
  }

  async function saveTemplate(draft: Template, copy: boolean) {
    const latest = templates.find(item => item.id === draft.id)
    const template = copy ? { ...draft, id: crypto.randomUUID(), version: 1 }
      : { ...draft, version: (latest?.version ?? draft.version - 1) + 1 }
    await desktop.saveTemplate(template)
    setTemplates(current => latest && !copy
      ? current.map(item => item.id === template.id ? template : item) : [...current, template])
    const blockId = templateForm?.blockId
    if (blockId) {
      const keep = (wire: Wire) =>
        (wire.from !== blockId || template.outputs.includes(wire.output)) &&
        (wire.to !== blockId || template.inputs.includes(wire.input))
      const removed = wires.length - wires.filter(keep).length
      setProject(current => ({
        ...current,
        blocks: current.blocks.map(block => block.id === blockId
          ? { ...block, data: { template, params: { ...template.defaults } } } : block),
        wires: current.wires.filter(keep),
      }))
      markDirty()
      setStatus(removed ? `Блок обновлён. Удалено связей с изменёнными портами: ${removed}.` : 'Блок на доске обновлён.')
    }
    setTemplateForm(undefined)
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

  function replaceProject(next: Project, existing = false) {
    setProject(next)
    setSaved(existing)
    setDirty(false)
    setResult(undefined)
    cancelConnection()
    setProjects(undefined)
    setStatus('')
    board.current?.fit(next.blocks)
  }

  const confirmDiscard = () => !dirty || window.confirm('Схема содержит несохранённые изменения. Продолжить?')

  return <main className="workspace">
    <section className="work-area">
      <header className="toolbar">
        <FileMenu actions={[
            { label: 'Создать', disabled: saving, run: () => createNew() },
            { label: 'Сохранить', shortcut: 'Ctrl + S', disabled: saving, run: () => requestSave(false) },
            { label: 'Сохранить как', shortcut: 'Ctrl + Shift + S', disabled: saving, run: () => requestSave(true) },
            { label: 'Открыть', disabled: busy || saving, run: async () => {
              try { setProjects(await desktop.projects()) }
              catch (reason) { setStatus(String(reason)) }
            } },
          ]} />
        <div className="project-title">
          {project.title}
        </div>
        <div className="toolbar-actions">
          {result && <button onClick={() => setShowResult(true)}>Результат</button>}
          <button className="primary" onClick={() => void run()} disabled={busy || !blocks.length}>Запустить</button>
          {busy && <button onClick={() => { void desktop.cancelRun().catch(reason => setStatus(String(reason))) }}>Отменить</button>}
        </div>
      </header>
      <Board ref={board} blocks={blocks} wires={wires} draft={draft}
        pending={menu?.kind === 'confirm' ? menu.wire : undefined}
        onGestureStart={() => setMenu(undefined)}
        onEmpty={cancelConnection} onConnect={targetLink} onEditBlock={editBlock}
        onBlockMenu={({ client, world }, block) => {
          cancelConnection()
          setMenu({ kind: 'block', ...client, world, block })
        }}
        onWireMenu={(client, wire) => {
          cancelConnection()
          setMenu({ kind: 'wire', ...client, wire })
        }}
        onMoveBlock={(id, position) => {
          setProject(current => ({ ...current, blocks: current.blocks.map(block => block.id === id
            ? { ...block, position: freePosition(position, current.blocks, id) } : block) }))
          markDirty()
        }} />
      <footer className="status" role="status">{status || (draft ? 'Выберите блок для подключения. Esc — отмена.' : 'Перетащите пустой участок доски левой кнопкой.')}</footer>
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
        {menu.block.data.template.outputs.map(output => <button key={output} onClick={() => startLink(menu.block, output, menu.world)}>
          Добавить вывод{menu.block.data.template.outputs.length > 1 ? ` · ${output}` : ''}
        </button>)}
        <button onClick={() => editBlock(menu.block)}>Настроить</button>
        <button onClick={() => deleteBlock(menu.block.id)}>Удалить блок</button>
      </>}
      {menu.kind === 'wire' && <button onClick={() => {
        setProject(current => ({ ...current, wires: current.wires.filter(wire => wire.id !== menu.wire.id) }))
        markDirty()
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
          markDirty()
          cancelConnection()
        }}>Да</button><button onClick={cancelConnection}>Нет</button></div>
      </>}
    </div>}
    {configuration && <Dialog title={configuration.data.template.title} onClose={() => setConfiguration(undefined)}>
      <BlockSettings block={configuration} chooseFile={desktop.chooseFile} onSave={params => {
        setProject(current => ({ ...current, blocks: current.blocks.map(block => block.id === configuration.id
          ? { ...block, data: { ...block.data, params } } : block) }))
        markDirty()
        setConfiguration(undefined)
      }} />
    </Dialog>}
    {templateForm && <Dialog title={templateForm.template ? 'Изменить шаблон' : 'Создать Python-блок'} onClose={() => setTemplateForm(undefined)}>
      <TemplateForm template={templateForm.template} onSave={saveTemplate} onTest={desktop.test} />
    </Dialog>}
    {saveDialog && <Dialog title={saveDialog === 'copy' ? 'Сохранить схему как' : 'Сохранить схему'}
      onClose={() => { if (!saving) setSaveDialog(undefined) }}>
      <SaveProjectForm title={saveDialog === 'copy' ? project.title + ' — копия' : project.title}
        onSave={title => persistProject(title, saveDialog === 'copy')} />
    </Dialog>}
    {projects && <Dialog title="Открыть схему" onClose={() => setProjects(undefined)}>
      {projects.length === 0 && <p>Сохранённых схем пока нет.</p>}
      {projects.map(item => <button className="project-choice" key={item.id} onClick={async () => {
        if (!confirmDiscard()) return
        try { replaceProject(await desktop.openProject(item.id), true) }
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
