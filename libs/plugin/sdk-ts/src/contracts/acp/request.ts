import { create, type MessageInitShape } from '@bufbuild/protobuf'
import { HistoryRole, TaskRequestSchema, type HistoryMessage, type TaskRequest } from './acp_pb'

// About 64k tokens at 4 bytes a token: a connection does not tell the context window of its models.
const HISTORY_BUDGET = 256 * 1024

const encoder = new TextEncoder()
const measureText = (text: string): number => encoder.encode(text).length

/**
 * Creates the request of one prompt turn. The history, the prompt and the attached notes take 256 KiB at most:
 * the oldest turns of a longer history are left out whole.
 */
export function createTaskRequest(init: MessageInitShape<typeof TaskRequestSchema>): TaskRequest {
  const request = create(TaskRequestSchema, init)
  const texts = [request.prompt, ...request.contextNotes.map((note) => note.text)]
  const size = texts.reduce((sum, text) => sum + measureText(text), 0)
  request.history = limitHistory(request.history, HISTORY_BUDGET - size)
  return request
}

function limitHistory(history: HistoryMessage[], budget: number): HistoryMessage[] {
  let size = 0
  let start = history.length
  for (const [index, { role, text }] of [...history.entries()].reverse()) {
    size += measureText(text)
    if (size > budget) break
    if (role === HistoryRole.PERSON) start = index
  }
  return history.slice(start)
}
