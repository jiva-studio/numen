import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, describe, expect, it } from 'vitest'
import { findInstaller } from './installed-app.js'

const folders: string[] = []

const makeFolder = (...names: string[]): string => {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-installers-'))
  folders.push(folder)
  for (const name of names) fs.writeFileSync(path.join(folder, name), '')
  return folder
}

afterEach(() => {
  for (const folder of folders.splice(0)) fs.rmSync(folder, { recursive: true, force: true })
})

describe('findInstaller', () => {
  const builds = [
    'Numen-2026.12.0-nightly.5100.dmg',
    'Numen-2026.12.0-nightly.5100.exe',
    'numen_2026.12.0_windows_amd64.zip',
  ]

  it('takes the disk image on macOS and the setup program on Windows', () => {
    const folder = makeFolder(...builds)
    expect(findInstaller(folder, 'darwin')).toBe(path.join(folder, builds[0]))
    expect(findInstaller(folder, 'win32')).toBe(path.join(folder, builds[1]))
  })

  it('finds nothing when the run downloaded no installer for the system', () => {
    expect(findInstaller(makeFolder('numen_2026.12.0_windows_amd64.zip'), 'win32')).toBeUndefined()
    expect(findInstaller(undefined, 'darwin')).toBeUndefined()
    expect(findInstaller(makeFolder(...builds), 'linux')).toBeUndefined()
  })
})
