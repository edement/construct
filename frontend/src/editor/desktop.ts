import { Call } from '@wailsio/runtime'
import type { Project, RunResult, Template } from './model'

const service = 'instrument-workbench/internal/desktop.Service.'

function call<Result>(method: string, ...args: unknown[]): Promise<Result> {
  return Call.ByName(service + method, ...args) as Promise<Result>
}

export const desktop = {
  templates: () => call<Template[]>('Templates'),
  saveTemplate: (template: Template) => call<void>('SaveTemplate', template),
  projects: () => call<{ id: string; title: string }[]>('Projects'),
  openProject: (id: string) => call<Project>('OpenProject', id),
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
  test: (template: Template, input: string) => call<string>('TestPython', template, input),
}
