/** What a browser has and the window of a test file lacks. */
import { performance as nodePerformance } from 'node:perf_hooks'
import {
  ReadableStream,
  TextDecoderStream,
  TextEncoderStream,
  TransformStream,
  WritableStream,
} from 'node:stream/web'
import { afterAll, vi } from 'vitest'

const STREAMS = {
  ReadableStream,
  TextDecoderStream,
  TextEncoderStream,
  TransformStream,
  WritableStream,
}

Object.assign(globalThis, STREAMS)

const USER_TIMING = {
  clearMeasures: nodePerformance.clearMeasures.bind(nodePerformance),
  getEntriesByName: nodePerformance.getEntriesByName.bind(nodePerformance),
  measure: nodePerformance.measure.bind(nodePerformance),
}

// Fake timers read the methods they replace from the prototype.
Object.assign(Performance.prototype, USER_TIMING)

async function parseBody(this: Body): Promise<unknown> {
  return JSON.parse(await this.text())
}

// Node parses a body outside the window of the test file, where the prototypes of the parsed
// objects are not the ones `toStrictEqual` compares with.
Request.prototype.json = parseBody
Response.prototype.json = parseBody

// A named icon imports the icon set when it is first drawn, which can outlast the last test.
afterAll(() => vi.dynamicImportSettled())
