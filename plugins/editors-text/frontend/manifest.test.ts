/**
 * What the manifest of the Text Editor declares: the reader of plain text and markdown files, its
 * tab kind and the permissions it reads and writes the vault with.
 */
import { describe, expect, it } from 'vitest'

interface Manifest {
  readonly id: string
  readonly name: string
  readonly version: string
  readonly permissions: readonly string[]
  readonly contributes: {
    readonly tabKinds?: readonly { kind: string; title: string; icon?: string }[]
    readonly readers?: readonly { id: string; contentTypes: readonly string[]; rank?: string }[]
  }
}

const manifests = import.meta.glob('../manifest.json', {
  eager: true,
  import: 'default',
}) as Record<string, Manifest>
const packages = import.meta.glob('../package.json', { eager: true, import: 'default' }) as Record<
  string,
  { version: string }
>
const manifest = Object.values(manifests)[0] as Manifest
const packageJson = Object.values(packages)[0] as { version: string }

describe('the manifest of the Text Editor', () => {
  it('is the plugin Text Editor', () => {
    expect(manifest.id).toBe('md.numen.editors.text')
    expect(manifest.name).toBe('Text Editor')
    expect(packageJson.version).toBe(manifest.version)
  })

  it('declares one reader, of plain text and markdown files, as their default', () => {
    expect(manifest.contributes.readers).toStrictEqual([
      { id: 'text', contentTypes: ['text/plain', 'text/markdown'], rank: 'default' },
    ])
  })

  it('declares the tab kind of its reader with the file-type icon', () => {
    expect(manifest.contributes.tabKinds).toStrictEqual([
      { kind: 'reader:text', title: 'Text Editor', icon: 'file-type' },
    ])
  })

  it('reads and writes the vault', () => {
    expect([...manifest.permissions].sort()).toStrictEqual(['vault:read', 'vault:write'])
  })
})
