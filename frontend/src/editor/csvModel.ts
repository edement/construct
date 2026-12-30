import type { Block, Point } from './model'

export type CSVProfile = {
  name?: string
  delimiter?: string
  aliases?: Record<string, string[]>
  mapping?: Record<string, string>
}

export type CSVOutput = { id: string; name: string; fields?: string[]; all: boolean }
export type CSVPreview = {
  headers: string[]
  fields: { name: string; header?: string; candidates?: string[] }[]
  rows: Record<string, unknown>[]
  delimiter: string
  warning?: string
}
export type FileDrop = Point & { paths: string[] }

export function csvProfile(params: Block['data']['params']): CSVProfile {
  try { return JSON.parse(params.profile) ?? {} } catch { return {} }
}

const outputCache = new WeakMap<Block['data']['params'], CSVOutput[]>()

export function csvOutputs(params: Block['data']['params']): CSVOutput[] {
  const cached = outputCache.get(params)
  if (cached) return cached
  let outputs: CSVOutput[] = [{ id: 'data', name: 'Все столбцы', all: true }]
  try {
    const raw = JSON.parse(params.outputs)
    if (Array.isArray(raw)) outputs = raw
  } catch { /* Older or damaged settings can be replaced from the dialog. */ }
  outputCache.set(params, outputs)
  return outputs
}

export function outputsOf(block: Block) {
  return block.data.template.operation === 'csv' ? csvOutputs(block.data.params)
    : block.data.template.outputs.map(id => ({ id, name: id }))
}

export function outputIssue(output: CSVOutput, preview: CSVPreview): string {
  const fields = new Map(preview.fields.map(field => [field.name, field]))
  const unavailable = output.all
    ? preview.fields.filter(field => field.candidates?.length).map(field => field.name)
    : (output.fields ?? []).filter(name => !fields.get(name)?.header)
  return unavailable.length ? `Проверьте столбцы: ${unavailable.join(', ')}` : ''
}

export function acceptsConnection(source: Block, target: Block): boolean {
  const targetType = target.data.template.operation
  if (source.data.template.operation === 'python') return true
  if (source.data.template.operation !== 'csv') return targetType !== 'column'
  return ['column', 'preview', 'export', 'python'].includes(targetType)
}
