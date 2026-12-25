import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { keepCompilation, placeCompilation } from './pdfium.js'
import { getPluginCacheFolder } from './platform.js'

const MODULE = path.join('wazero', 'wazero-v1-amd64-linux', 'module')

describe('the compiled PDFium of a run', () => {
  let root = ''
  let remove: (() => void) | undefined

  const createState = (name: string): string => {
    const state = path.join(root, name)
    fs.mkdirSync(state)
    return state
  }

  const compile = (state: string): void => {
    const file = path.join(getPluginCacheFolder(state, 'md.numen.readers.pdf'), MODULE)
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, 'compiled')
  }

  beforeEach(() => {
    root = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-pdfium-test-'))
  })

  afterEach(() => {
    remove?.()
    remove = undefined
    fs.rmSync(root, { recursive: true, force: true })
  })

  it.each(['md.numen.readers.pdf', 'md.numen.engines.ocr'])('is in the cache of %s before a server starts', (plugin) => {
    const first = createState('first')
    compile(first)
    remove = keepCompilation(first)
    const second = createState('second')

    placeCompilation(second)

    expect(fs.readFileSync(path.join(getPluginCacheFolder(second, plugin), MODULE), 'utf8')).toBe('compiled')
  })

  it('leaves a server as it is after the run removed it', () => {
    const first = createState('first')
    compile(first)
    keepCompilation(first)()
    const second = createState('second')

    placeCompilation(second)

    expect(fs.readdirSync(second)).toEqual([])
  })

  it('throws when the server compiled nothing', () => {
    expect(() => keepCompilation(createState('first'))).toThrow('the server kept no compiled PDFium')
  })
})
