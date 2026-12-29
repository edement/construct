import { useState, type ReactNode } from 'react'
import type { Block, Template } from './model'

const labels: Record<string, string> = {
  path: 'Файл', format: 'Формат', field: 'Поле значения (для объектов JSON)',
  factor: 'Множитель', offset: 'Смещение', min: 'Минимум', max: 'Максимум',
  tolerance: 'Допуск по времени', expression: 'Выражение',
  overwrite: 'Перезаписать существующий файл',
}

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return <div className="backdrop" onMouseDown={event => { if (event.target === event.currentTarget) onClose() }}>
    <section className="dialog" role="dialog" aria-modal="true" aria-label={title}>
      <header><h2>{title}</h2><button onClick={onClose} aria-label="Закрыть">×</button></header>
      {children}
    </section>
  </div>
}

export function SaveProjectForm({ title, onSave }: {
  title: string; onSave: (title: string) => Promise<void>
}) {
  const [name, setName] = useState(title)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  return <form onSubmit={async event => {
    event.preventDefault()
    if (busy) return
    if (!name.trim()) { setError('Введите название схемы.'); return }
    setBusy(true)
    try { await onSave(name.trim()) }
    catch (reason) { setError(String(reason)) }
    finally { setBusy(false) }
  }}>
    <label>Название схемы<input autoFocus required value={name} onFocus={event => event.target.select()}
      onChange={event => setName(event.target.value)} /></label>
    {error && <p role="alert">{error}</p>}
    <footer><button className="primary" disabled={busy}>Сохранить</button></footer>
  </form>
}

export function BlockSettings({ block, onSave, chooseFile }: {
  block: Block; onSave: (params: Record<string, string>) => void
  chooseFile: (output: boolean) => Promise<string>
}) {
  const [params, setParams] = useState(block.data.params)
  const [error, setError] = useState('')
  const set = (key: string, value: string) => setParams(current => ({ ...current, [key]: value }))
  return <form onSubmit={event => { event.preventDefault(); onSave(params) }}>
    {Object.entries(params).map(([key, value]) => <label key={key}>{labels[key] ?? key}
      <span className="line">
        {key === 'format' ?
          <select name={key} value={value} onChange={event => set(key, event.target.value)}>
            <option value="json">JSON</option><option value="bin">BIN (float64 LE)</option>
          </select> : key === 'overwrite' ?
          <select name={key} value={value} onChange={event => set(key, event.target.value)}>
            <option value="false">Нет</option><option value="true">Да</option>
          </select> :
          <input name={key} value={value} onChange={event => set(key, event.target.value)} />}
        {key === 'path' && <button type="button" onClick={async () => {
          try {
            const path = await chooseFile(block.data.template.operation === 'export')
            if (path) set(key, path)
          } catch (reason) { setError(String(reason)) }
        }}>Обзор</button>}
      </span>
    </label>)}
    {!Object.keys(params).length && <p>У блока нет настраиваемых параметров.</p>}
    {error && <p role="alert">{error}</p>}
    <footer><button className="primary">Сохранить</button></footer>
  </form>
}

const example = 'def run(inputs, params):\n    return {"values": [x * 2 for x in inputs["values"]]}\n'

export function TemplateForm({ template, onSave, onTest }: {
  template?: Template
  onSave: (template: Template, copy: boolean) => Promise<void>
  onTest: (template: Template, input: string) => Promise<string>
}) {
  const [title, setTitle] = useState(template?.title ?? '')
  const [inputs, setInputs] = useState(template?.inputs.join(', ') ?? 'values')
  const [outputs, setOutputs] = useState(template?.outputs.join(', ') ?? 'values')
  const [defaults, setDefaults] = useState(JSON.stringify(template?.defaults ?? {}))
  const [code, setCode] = useState(template?.code ?? example)
  const [testInput, setTestInput] = useState(() => JSON.stringify(
    Object.fromEntries((template?.inputs ?? ['values']).map(name => [name, [1, 2, 3]])),
  ))
  const [copyTitle, setCopyTitle] = useState<string>()
  const [feedback, setFeedback] = useState('')
  const [busy, setBusy] = useState(false)
  const collect = (name: string): Template => {
    const ports = (raw: string) => {
      const names = raw.split(',').map(name => name.trim()).filter(Boolean)
      if (new Set(names).size !== names.length || names.some(name => !/^[a-zA-Z_]\w*$/.test(name))) {
        throw new Error('Имена портов должны быть уникальными идентификаторами.')
      }
      return names
    }
    const parameters = JSON.parse(defaults)
    if (!parameters || typeof parameters !== 'object' || Array.isArray(parameters) ||
      Object.values(parameters).some(value => typeof value !== 'string')) {
      throw new Error('Параметры должны быть объектом JSON со строковыми значениями.')
    }
    if (!name.trim() || !code.trim() || !ports(outputs).length) {
      throw new Error('Укажите название, код и хотя бы один выход.')
    }
    return {
      id: template?.id ?? crypto.randomUUID(), version: (template?.version ?? 0) + 1,
      operation: 'python', title: name.trim(), code, inputs: ports(inputs),
      outputs: ports(outputs), defaults: parameters,
    }
  }
  const perform = async (test: boolean) => {
    if (busy) return
    setBusy(true)
    try {
      const value = collect(test ? title : copyTitle ?? title)
      if (test) setFeedback(await onTest(value, testInput))
      else await onSave(value, copyTitle !== undefined)
    } catch (reason) { setFeedback(String(reason)) }
    finally { setBusy(false) }
  }
  return <form onSubmit={event => { event.preventDefault(); void perform(false) }}>
    <label>Название<input autoFocus required={copyTitle === undefined} value={title} onChange={event => setTitle(event.target.value)} /></label>
    <div className="line">
      <label>Входы через запятую<input value={inputs} onChange={event => setInputs(event.target.value)} /></label>
      <label>Выходы через запятую<input required value={outputs} onChange={event => setOutputs(event.target.value)} /></label>
    </div>
    <label>Параметры (JSON)<input value={defaults} onChange={event => setDefaults(event.target.value)} /></label>
    <label>Код Python<textarea spellCheck={false} rows={7} value={code} onChange={event => setCode(event.target.value)} /></label>
    <label className="import">Импортировать .py<input type="file" accept=".py" onChange={async event => {
      const file = event.target.files?.[0]
      if (file) setCode(await file.text())
    }} /></label>
    <details>
      <summary>Проверить на тестовых данных</summary>
      <label>Входные данные (JSON)<textarea rows={2} value={testInput} onChange={event => setTestInput(event.target.value)} /></label>
      <button type="button" disabled={busy} onClick={() => void perform(true)}>Проверить</button>
    </details>
    {feedback && <pre role="status">{feedback}</pre>}
    {copyTitle !== undefined && <label>Новое название<input autoFocus required value={copyTitle}
      onFocus={event => event.target.select()} onChange={event => setCopyTitle(event.target.value)} /></label>}
    <footer className="line">
      {copyTitle !== undefined
        ? <button type="button" disabled={busy} onClick={() => setCopyTitle(undefined)}>Отмена</button>
        : template && <button type="button" disabled={busy} onClick={() => setCopyTitle(title + ' — копия')}>Сохранить как</button>}
      <button className="primary" disabled={busy}>{copyTitle !== undefined ? 'Сохранить копию' : template ? 'Сохранить' : 'Сохранить блок'}</button>
    </footer>
  </form>
}
