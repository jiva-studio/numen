import { describe, expect, it } from 'vitest'
import { createEarlierTurn, createTaskRequest } from './index'

const KIB = 1024

const listTexts = (history: readonly { readonly text: string }[]) =>
  history.map(({ text }) => text.slice(0, 2))

const createTurns = (count: number, size: number) =>
  Array.from({ length: count }, (_, index) =>
    createEarlierTurn(`q${index}`.padEnd(size / 2), `a${index}`.padEnd(size / 2, '.')),
  ).flat()

describe('createTaskRequest', () => {
  it('keeps every earlier message within the budget in its order', () => {
    const request = createTaskRequest({ prompt: 'Next', history: createTurns(3, KIB) })

    expect(listTexts(request.history)).toEqual(['q0', 'a0', 'q1', 'a1', 'q2', 'a2'])
  })

  it('leaves out the oldest turns whole', () => {
    const request = createTaskRequest({ prompt: 'Next', history: createTurns(3, 100 * KIB) })

    expect(listTexts(request.history)).toEqual(['q1', 'a1', 'q2', 'a2'])
  })

  it('leaves out a question together with its answer when only the answer fits', () => {
    const history = [
      ...createEarlierTurn('q0'.padEnd(200 * KIB), 'a0'.padEnd(100 * KIB, '.')),
      ...createEarlierTurn('q1', 'a1'),
    ]

    expect(listTexts(createTaskRequest({ prompt: 'Next', history }).history)).toEqual(['q1', 'a1'])
  })

  it('counts the prompt and the attached notes', () => {
    const history = createTurns(2, 100 * KIB)
    const text = 'x'.repeat(30 * KIB)
    const contextNotes = [{ path: 'Garden.md', title: 'Garden', text }]

    const request = createTaskRequest({ prompt: text, contextNotes, history })

    expect(listTexts(request.history)).toEqual(['q1', 'a1'])
    expect(request.prompt).toBe(text)
    expect(request.contextNotes[0]?.text).toBe(text)
  })

  it('counts the bytes of a text and not its characters', () => {
    const history = [
      ...createEarlierTurn('q0', 'я'.repeat(150 * KIB)),
      ...createEarlierTurn('q1', 'a1'),
    ]

    expect(listTexts(createTaskRequest({ prompt: 'Next', history }).history)).toEqual(['q1', 'a1'])
  })
})
