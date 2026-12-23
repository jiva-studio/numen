import { describe, expect, it } from 'vitest'
import { asFailure, asValue, type Result } from '@numen/result'
import { createKnownValue } from './knownValue'

function createRead() {
  let answer: (value: Result<string, string>) => void = () => undefined
  const answered = new Promise<Result<string, string>>((resolve) => {
    answer = resolve
  })
  return { answer, read: () => answered }
}

describe('createKnownValue', () => {
  it('drops the answer of a read that began before the one it already took', async () => {
    const known = createKnownValue('')
    const older = createRead()
    const newer = createRead()
    const reads = [known.update(older.read), known.update(newer.read)]

    newer.answer(asValue('new'))
    older.answer(asValue('old'))
    await Promise.all(reads)

    expect(known.current.value).toBe('new')
  })

  it('takes the answer of an earlier read when the later one failed', async () => {
    const known = createKnownValue('')
    const older = createRead()
    const newer = createRead()
    const reads = [known.update(older.read), known.update(newer.read)]

    newer.answer(asFailure('no network'))
    older.answer(asValue('old'))
    await Promise.all(reads)

    expect(known.current.value).toBe('old')
  })

  it('keeps a value set while a read waits, and gives way to a read that began after it', async () => {
    const known = createKnownValue('')
    const waiting = createRead()
    const reading = known.update(waiting.read)
    known.set('set')
    waiting.answer(asValue('old'))
    await reading
    expect(known.current.value).toBe('set')

    await known.update(() => Promise.resolve(asValue('new')))

    expect(known.current.value).toBe('new')
  })

  it('keeps the value when a read fails', async () => {
    const known = createKnownValue('known')

    const answer = await known.update(() => Promise.resolve(asFailure('no network')))

    expect(answer).toStrictEqual(asFailure('no network'))
    expect(known.current.value).toBe('known')
  })
})
