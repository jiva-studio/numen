// @vitest-environment node
/** The setup file, loaded where streams are missing and a body is parsed in another realm. */
import { existsSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { UNIT_TESTS } from './vitest'

const STREAMS = [
  'ReadableStream',
  'TextDecoderStream',
  'TextEncoderStream',
  'TransformStream',
  'WritableStream',
]

const BODY = { vaults: [{ id: 'v1', tags: ['Port', 'Sea'] }] }

const parseOutsideWindow = async (body: Body): Promise<unknown> =>
  runInNewContext(`(${await body.text()})`)

const createRequest = (): Request =>
  new Request('http://localhost/', { method: 'POST', body: JSON.stringify(BODY) })

describe('the setup file of the unit tests', () => {
  beforeAll(async () => {
    function parseBody(this: Body) {
      return parseOutsideWindow(this)
    }
    Request.prototype.json = parseBody
    Response.prototype.json = parseBody
    expect(await createRequest().json()).not.toStrictEqual(BODY)
    expect(await Response.json(BODY).json()).not.toStrictEqual(BODY)
    for (const name of STREAMS) Reflect.deleteProperty(globalThis, name)
    vi.stubGlobal('Performance', class {})

    vi.resetModules()
    await import('./vitestSetup')
  })

  afterAll(() => {
    vi.unstubAllGlobals()
  })

  it('is a file the setting names', () => {
    expect(UNIT_TESTS.setupFiles.map((path) => existsSync(path))).toStrictEqual([true])
  })

  it('parses a response body into objects equal to a literal', async () => {
    expect(await Response.json(BODY).json()).toStrictEqual(BODY)
  })

  it('parses a request body into objects equal to a literal', async () => {
    expect(await createRequest().json()).toStrictEqual(BODY)
  })

  it('records a measure of the page and clears it', () => {
    const page = new Performance()

    page.measure('watering', { start: 100, end: 131 })
    expect(page.getEntriesByName('watering')).toMatchObject([{ startTime: 100, duration: 31 }])

    page.clearMeasures('watering')
    expect(page.getEntriesByName('watering')).toHaveLength(0)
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
