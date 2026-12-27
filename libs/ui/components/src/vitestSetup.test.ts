// @vitest-environment node
/** The setup file, loaded where streams are missing and a body is parsed in another realm. */
import { existsSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { UNIT_TESTS } from './vitest'

const STREAMS = [
  'ReadableStream',
  'TextDecoderStream',
  'TextEncoderStream',
  'TransformStream',
  'WritableStream',
]

const BODY = { vaults: [{ id: 'v1', tags: ['Port', 'Sea'] }] }

const parseOutsideWindow = async (response: Response): Promise<unknown> =>
  runInNewContext(`(${await response.text()})`)

describe('the setup file of the unit tests', () => {
  beforeAll(async () => {
    Response.prototype.json = function parseBody(this: Response) {
      return parseOutsideWindow(this)
    }
    expect(await Response.json(BODY).json()).not.toStrictEqual(BODY)
    for (const name of STREAMS) Reflect.deleteProperty(globalThis, name)

    vi.resetModules()
    await import('./vitestSetup')
  })

  it('is a file the setting names', () => {
    expect(UNIT_TESTS.setupFiles.map((path) => existsSync(path))).toStrictEqual([true])
  })

  it('parses a response body into objects equal to a literal', async () => {
    expect(await Response.json(BODY).json()).toStrictEqual(BODY)
  })

  it.each(STREAMS)('defines %s', (name) => {
    expect(Reflect.get(globalThis, name)).toBeTypeOf('function')
  })

  it('decodes a response body through a text stream', async () => {
    const { body } = new Response('Water the beans')
    const reader = body?.pipeThrough(new TextDecoderStream()).getReader()
    const chunk = await reader?.read()

    expect(chunk?.value).toBe('Water the beans')
  })

  it('rejects a body that is not JSON', async () => {
    await expect(new Response('not JSON').json()).rejects.toThrow(SyntaxError)
  })
})
