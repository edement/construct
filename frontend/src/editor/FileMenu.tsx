import { useState } from 'react'

export type FileAction = { label: string; shortcut?: string; disabled?: boolean; run: () => void }

export function FileMenu({ actions }: { actions: FileAction[] }) {
  const [open, setOpen] = useState(false)
  return <div className="file-menu" onBlur={event => {
    if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false)
  }} onKeyDown={event => {
    if (event.key === 'Escape' && open) {
      setOpen(false)
      event.currentTarget.querySelector('button')?.focus()
    }
  }}>
    <button aria-expanded={open} onClick={() => setOpen(current => !current)}>Файл</button>
    {open && <div className="file-actions">
      {actions.map(action => <button key={action.label} disabled={action.disabled} onClick={() => {
        setOpen(false)
        action.run()
      }}>{action.label}{action.shortcut && <kbd>{action.shortcut}</kbd>}</button>)}
    </div>}
  </div>
}
