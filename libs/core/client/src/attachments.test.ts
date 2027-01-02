import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { createFileRpc, WIRE_ERROR_CODE } from './clients'
import { createAttachmentClient } from './attachments'
import { createCoreTransport } from './testing/router'

describe('attachment bytes', () => {
  it('sends the path and the bytes intact and returns the path of a new file', async () => {
    const path = 'Images/Sea #1.png'
    const bytes = new Uint8Array([0, 128, 255])
    const transport = createCoreTransport({
      files: {
        createFileBytes: (request) => {
          expect(request.path).toBe(path)
          expect(request.content).toEqual(bytes)
          return { isIndexOutdated: true }
        },
        readFileBytes: (request) => {
          expect(request.path).toBe(path)
          return { content: bytes }
        },
      },
    })
    const files = createAttachmentClient(createFileRpc(transport))
    expect(await files.createBytes(path, bytes)).toEqual(asValue(path))
    expect(await files.readBytes(path)).toEqual(asValue(bytes))
  })

  it('reports a collision and an unavailable file separately', async () => {
    const transport = createCoreTransport({
      files: {
        createFileBytes: () => ({ error: WIRE_ERROR_CODE.ALREADY_EXISTS }),
        readFileBytes: () => ({ error: WIRE_ERROR_CODE.NOT_FOUND }),
      },
    })
    const files = createAttachmentClient(createFileRpc(transport))
    expect(await files.createBytes('a.png', new Uint8Array())).toEqual(asFailure('alreadyExists'))
    expect(await files.readBytes('gone.png')).toEqual(asFailure('notFound'))
  })

  it('reports an unreachable core without a file or a path', async () => {
    const files = createAttachmentClient(createFileRpc(createCoreTransport({})))
    expect(await files.readBytes('a.png')).toEqual(asFailure('unreachable'))
    expect(await files.createBytes('a.png', new Uint8Array())).toEqual(asFailure('unreachable'))
  })
})
