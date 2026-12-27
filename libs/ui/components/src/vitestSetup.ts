/** What a browser has and the window of a test file lacks. */
import {
  ReadableStream,
  TextDecoderStream,
  TextEncoderStream,
  TransformStream,
  WritableStream,
} from 'node:stream/web'

const STREAMS = {
  ReadableStream,
  TextDecoderStream,
  TextEncoderStream,
  TransformStream,
  WritableStream,
}

Object.assign(globalThis, STREAMS)

// Node parses a body outside the window of the test file, where the prototypes of the parsed
// objects are not the ones `toStrictEqual` compares with.
Response.prototype.json = async function parseBody(this: Response): Promise<unknown> {
  return JSON.parse(await this.text())
}
