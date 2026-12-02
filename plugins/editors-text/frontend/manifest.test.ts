/**
 * What the manifest of the Text Editor declares: the reader of plain text and markdown files, its
 * tab kind and the permissions it reads and writes the vault with.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as {
  id: string
  name: string
  version: string
  permissions: readonly string[]
  contributes: {
    tabKinds?: readonly { kind: string; title: string; icon?: string }[]
    readers?: readonly { id: string; contentTypes: readonly string[]; rank?: string }[]
  }
}

const packageJson = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../package.json'), 'utf8'),
) as { version: string }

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
