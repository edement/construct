import type { Template } from './model'

const categories = [
  { title: 'Источники', operations: ['csv', 'file'] },
  { title: 'Созданные блоки', operations: ['python'] },
  { title: 'Конечный результат', operations: ['preview', 'export'] },
  { title: 'Вычисления', operations: ['normalize', 'formula'] },
]

type BlockBankProps = {
  templates: Template[]
  onAdd: (template: Template) => void
  onCreate: () => void
  onEdit: (template: Template) => void
}

export function BlockBank({ templates, onAdd, onCreate, onEdit }: BlockBankProps) {
  const groups = categories.map(category => ({ ...category, templates: [] as Template[] }))
  const other = { title: 'Остальное', templates: [] as Template[] }

  for (const template of templates) {
    const group = groups.find(group => group.operations.includes(template.operation)) ?? other
    group.templates.push(template)
  }

  return <aside className="bank">
    <header><h2>Банк блоков</h2><button onClick={onCreate}>Создать блок</button></header>
    <div className="bank-groups">
      {[...groups, other].map(group => <details key={group.title} open>
        <summary>{group.title}</summary>
        <ul>{group.templates.map(template => <li key={template.id}>
          <button className="template" onClick={() => onAdd(template)}>{template.title}</button>
          {template.operation === 'python' && <button aria-label={`Изменить ${template.title}`} title="Изменить шаблон"
            onClick={() => onEdit(template)}>✎</button>}
        </li>)}</ul>
      </details>)}
    </div>
  </aside>
}
