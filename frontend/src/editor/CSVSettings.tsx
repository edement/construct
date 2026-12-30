import { useEffect, useState } from 'react'
import { csvOutputs, csvProfile, outputIssue, type CSVOutput, type CSVPreview, type CSVProfile } from './csvModel'
import { desktop } from './desktop'
import type { Block } from './model'

export function CSVSettings({ block, onSave }: {
  block: Block
  onSave: (params: Block['data']['params']) => void
}) {
  const [path, setPath] = useState(block.data.params.path)
  const [profile, setProfile] = useState(() => csvProfile(block.data.params))
  const [profiles, setProfiles] = useState<CSVProfile[]>([])
  const [profileName, setProfileName] = useState(profile.name ?? '')
  const [outputs, setOutputs] = useState(() => csvOutputs(block.data.params))
  const [preview, setPreview] = useState<CSVPreview>()
  const [previewError, setPreviewError] = useState('')
  const [checking, setChecking] = useState(false)
  const [savingProfile, setSavingProfile] = useState(false)
  const [message, setMessage] = useState('')
  const [fieldName, setFieldName] = useState('')

  useEffect(() => {
    desktop.csvProfiles().then(setProfiles).catch(reason => setMessage(String(reason)))
  }, [])

  useEffect(() => {
    setPreviewError('')
    setChecking(Boolean(path.trim()))
    if (!path.trim()) {
      setPreview(undefined)
      return
    }
    let active = true
    const timer = window.setTimeout(() => {
      desktop.inspectCSV(path.trim(), profile).then(value => {
        if (active) setPreview(value)
      }).catch(reason => {
        if (active) {
          setPreview(undefined)
          setPreviewError(String(reason))
        }
      }).finally(() => {
        if (active) setChecking(false)
      })
    }, 170)
    return () => { active = false; window.clearTimeout(timer) }
  }, [path, profile])

  function updateOutput(id: string, change: Partial<CSVOutput>) {
    setOutputs(current => current.map(out => out.id === id ? { ...out, ...change } : out))
  }

  function mapField(name: string, source: string) {
    const mapping = { ...profile.mapping }
    if (source) mapping[name] = source
    else delete mapping[name]
    setProfile({ ...profile, mapping })
  }

  function addField() {
    const name = fieldName.trim()
    if (!name || preview?.fields.some(field => field.name.toLowerCase() === name.toLowerCase())) {
      setMessage('Введите новое имя поля, которого ещё нет в сопоставлении.')
      return
    }
    setProfile({ ...profile, aliases: { ...profile.aliases, [name]: [] } })
    setFieldName('')
    setMessage(`Выберите исходный столбец для поля «${name}».`)
  }

  async function saveProfile() {
    const name = profileName.trim()
    if (!name) { setMessage('Укажите название профиля.'); return }
    if (profiles.some(item => item.name?.toLowerCase() === name.toLowerCase()) &&
      !window.confirm(`Обновить профиль «${name}»?`)) return
    const item = { ...profile, name }
    setSavingProfile(true)
    try {
      await desktop.saveCSVProfile(item)
      setProfile(item)
      setProfiles(await desktop.csvProfiles())
      setMessage('Профиль сохранён.')
    } catch (reason) { setMessage(String(reason)) }
    finally { setSavingProfile(false) }
  }

  function apply() {
    const names = outputs.map(out => out.name.trim().toLowerCase())
    if (!outputs.length || names.some(name => !name) || new Set(names).size !== names.length ||
      outputs.some(out => !out.all && !out.fields?.length)) {
      setMessage('Задайте уникальные названия выходов и выберите столбцы для каждого выхода.')
      return
    }
    onSave({
      path: path.trim(), profile: JSON.stringify(profile),
      outputs: JSON.stringify(outputs.map(out => ({ ...out, name: out.name.trim() }))),
    })
  }

  const fields = preview?.fields ?? []
  const availableNames = fields.filter(field => field.header || field.candidates?.length).map(field => field.name)
  const ambiguous = fields.some(field => field.candidates?.length)
  const previewColumns = preview ? Object.keys(preview.rows[0] ?? {}) : []

  return <form className="csv-settings" onSubmit={event => { event.preventDefault(); apply() }}>
    <label>Файл CSV
      <span className="line"><input value={path} onChange={event => setPath(event.target.value)} />
        <button type="button" onClick={async () => {
          try { const selected = await desktop.chooseCSV(); if (selected) setPath(selected) }
          catch (reason) { setMessage(String(reason)) }
        }}>Обзор</button></span>
    </label>
    <div className="line">
      <label>Профиль
        <select value={profiles.some(item => item.name === profile.name) ? profile.name : ''} onChange={event => {
          const next = profiles.find(item => item.name === event.target.value) ?? {}
          setProfile(next)
          setProfileName(next.name ?? '')
        }}>
          <option value="">Автоматическое сопоставление</option>
          {profiles.map(item => <option key={item.name}>{item.name}</option>)}
        </select>
      </label>
      <label>Разделитель
        <select value={profile.delimiter ?? ''} onChange={event => setProfile({ ...profile, delimiter: event.target.value })}>
          <option value="">Определить автоматически</option><option value=",">Запятая</option>
          <option value=";">Точка с запятой</option><option value={'\t'}>Табуляция</option>
        </select>
      </label>
    </div>
    <label>Название профиля
      <span className="line"><input value={profileName} maxLength={100} onChange={event => setProfileName(event.target.value)} />
        <button type="button" disabled={savingProfile} onClick={() => void saveProfile()}>Сохранить профиль</button></span>
    </label>
    {checking && <p role="status">Чтение заголовков…</p>}
    {previewError && <p role="alert">{previewError}</p>}
    {preview?.warning && <p role="status">{preview.warning}</p>}
    {ambiguous && <p role="alert">Уточните совпадения столбцов в сопоставлении.</p>}
    {preview && <details open={ambiguous || undefined}>
      <summary>Сопоставление столбцов</summary>
      <label>Своё поле
        <span className="line"><input value={fieldName} maxLength={100} onChange={event => setFieldName(event.target.value)} />
          <button type="button" onClick={addField}>Добавить поле</button></span>
      </label>
      <div className="csv-mapping">
        {fields.map(field => {
          const value = profile.mapping?.[field.name] ?? ''
          const headers = [...new Set(preview.headers.filter(Boolean))]
          const automatic = field.header || (field.candidates?.length ? field.candidates.join(' / ') : 'нет в файле')
          return <label key={field.name}>{field.name}
            <select aria-label={`Столбец для ${field.name}`} value={value} onChange={event => mapField(field.name, event.target.value)}>
              <option value="">Авто · {automatic}</option>
              {value && !headers.includes(value) && <option value={value}>{value} · нет в файле</option>}
              {headers.map(header => <option key={header}>{header}</option>)}
            </select>
          </label>
        })}
      </div>
    </details>}
    {preview && preview.rows.length > 0 && <details>
      <summary>Предпросмотр ({preview.rows.length} строк)</summary>
      <div className="csv-table"><table>
        <thead><tr>{previewColumns.map(column => <th key={column}>{column}</th>)}</tr></thead>
        <tbody>{preview.rows.map((row, index) => <tr key={index}>
          {previewColumns.map(column => <td key={column}>{String(row[column] ?? '—')}</td>)}
        </tr>)}</tbody>
      </table></div>
    </details>}
    <h3>Выходы</h3>
    {outputs.map((out, index) => {
      const choices = [...new Set([...availableNames, ...(out.fields ?? [])])]
      const issue = preview && outputIssue(out, preview)
      return <fieldset key={out.id} className="csv-output">
        <legend>Выход {index + 1}</legend>
        <div className="line">
          <label>Название<input value={out.name} onChange={event => updateOutput(out.id, { name: event.target.value })} /></label>
          <button type="button" disabled={outputs.length === 1} onClick={() => setOutputs(current => current.filter(item => item.id !== out.id))}>Удалить</button>
        </div>
        <label className="csv-check"><input type="checkbox" checked={out.all} onChange={event =>
          updateOutput(out.id, { all: event.target.checked })} /> Все распознанные столбцы</label>
        {!out.all && <div className="csv-fields">
          {choices.length === 0 && <p>Выберите CSV, чтобы увидеть его столбцы.</p>}
          {choices.map(name => <label className="csv-check" key={name}>
            <input type="checkbox" checked={out.fields?.includes(name) ?? false} onChange={event => {
              const previous = out.fields ?? []
              updateOutput(out.id, { fields: event.target.checked ? [...previous, name] : previous.filter(field => field !== name) })
            }} /> {name}
          </label>)}
        </div>}
        {issue && <p role="status">{issue}</p>}
      </fieldset>
    })}
    {message && <p role="status">{message}</p>}
    <footer className="line">
      <button type="button" disabled={outputs.length >= 32} onClick={() => setOutputs(current => [
        ...current, { id: crypto.randomUUID(), name: '', fields: [], all: false },
      ])}>Добавить выход</button>
      <button className="primary">Сохранить</button>
    </footer>
  </form>
}
