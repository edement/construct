import { Call, Events } from '@wailsio/runtime'
import type { Project, RunResult, Template, Wire } from './model'
import type { CSVPreview, CSVProfile, FileDrop } from './csvModel'

const service = 'instrument-workbench/internal/desktop.Service.'

function call<Result>(method: string, ...args: unknown[]): Promise<Result> {
  return Call.ByName(service + method, ...args) as Promise<Result>
}

export const desktop = {
  templates: () => call<Template[]>('Templates'),
  saveTemplate: (template: Template) => call<void>('SaveTemplate', template),
  projects: () => call<{ id: string; title: string }[]>('Projects'),
  openProject: async (id: string): Promise<Project> => {
    const project = await call<Omit<Project, 'wires'> & { wires: (Wire & { inputAlias?: string })[] }>('OpenProject', id)
    return {
      ...project, wires: project.wires.map(({ inputAlias, ...wire }) => ({ ...wire, input: inputAlias || wire.input })),
    }
  },
  saveProject: (project: Project) => call<void>('SaveProject', {
    ...project,
    blocks: project.blocks.map(({ id, type, position, width, height, data }) => ({
      id, type, position, width, height, data: { template: data.template, params: data.params },
    })),
  }),
  run: (project: Project) => call<RunResult>('Run', {
    blocks: project.blocks.map(({ id, data }) => ({ id, template: data.template, params: data.params })),
    wires: project.wires,
  }),
  cancelRun: () => call<void>('CancelRun'),
  chooseFile: (output: boolean) => call<string>('ChooseFile', output),
  chooseCSV: () => call<string>('ChooseCSV'),
  csvProfiles: () => call<CSVProfile[]>('CSVProfiles'),
  saveCSVProfile: (profile: CSVProfile) => call<void>('SaveCSVProfile', profile),
  inspectCSV: (path: string, profile: CSVProfile) => call<CSVPreview>('InspectCSV', path, JSON.stringify(profile)),
  onCSVFileDrop: (handler: (drop: FileDrop) => void) => Events.On('workbench:csv-drop', event => handler(event.data)),
  test: (template: Template, input: string) => call<string>('TestPython', template, input),
}
