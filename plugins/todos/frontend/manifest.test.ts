import { describe, expect, it } from 'vitest'
import { TODOS_VIEW } from './index'
import { TASKS_EXTENSION } from './editor'
import { SERVICE } from './api/todos'

interface Manifest {
  readonly id: string
  readonly version: string
  readonly services: readonly string[]
  readonly contributes: {
    readonly slots?: readonly { slot: string; view?: string }[]
    readonly editor?: {
      readonly extensions: readonly { id: string }[]
    }
  }
}

const files = import.meta.glob('../manifest.json', { eager: true, import: 'default' }) as Record<
  string,
  Manifest
>
const packages = import.meta.glob('../package.json', { eager: true, import: 'default' }) as Record<
  string,
  { version: string }
>
const manifest = Object.values(files)[0] as Manifest

describe('the manifest of the todos plugin', () => {
  it('declares the service the frontend calls', () => {
    expect(manifest.services).toEqual([SERVICE])
    expect(manifest.id).toBe(SERVICE)
  })

  it('declares the extension and view the frontend registers', () => {
    expect(manifest.contributes.editor?.extensions.map((one) => one.id)).toEqual([TASKS_EXTENSION])
    expect(manifest.contributes.slots?.map((one) => [one.slot, one.view])).toEqual([
      ['titleBar.status', TODOS_VIEW],
    ])
  })

  it('has the version of the package', () => {
    expect(Object.values(packages)[0]?.version).toBe(manifest.version)
  })
})
