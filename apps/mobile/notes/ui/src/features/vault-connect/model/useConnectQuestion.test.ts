/**
 * How the phone asks before it connects a vault whose notes differ from the synced vault, and connects only on yes.
 */
import { describe, expect, it } from 'vitest'
import type { ConnectRequest } from '@/entities/synced-vault'
import { PHONE_VAULT_ID } from '@/shared/testing/syncWire'
import { useConnectQuestion } from './useConnectQuestion'

const REQUEST: ConnectRequest = {
  vaultId: PHONE_VAULT_ID,
  mode: 'existing',
  remoteId: 'remote-Test',
}

function createQuestion() {
  const connected: ConnectRequest[] = []
  const question = useConnectQuestion(async (request) => {
    connected.push(request)
  })
  return { question, connected }
}

describe('useConnectQuestion', () => {
  it('asks nothing before a vault is connected', () => {
    expect(createQuestion().question.question.value).toBe('')
  })

  it('asks whether to get the vault when one note differs', () => {
    const { question, connected } = createQuestion()

    question.ask(REQUEST, 1)

    expect(question.question.value).toBe(
      '1 note differs from the vault in the cloud. Get it anyway?',
    )
    expect(connected).toHaveLength(0)
  })

  it('counts every note that differs in the question', () => {
    const { question } = createQuestion()

    question.ask(REQUEST, 3)

    expect(question.question.value).toBe(
      '3 notes differ from the vault in the cloud. Get it anyway?',
    )
  })

  it('connects the requested vault on confirm and clears the question', async () => {
    const { question, connected } = createQuestion()
    question.ask(REQUEST, 1)

    await question.confirm()

    expect(connected).toStrictEqual([REQUEST])
    expect(question.question.value).toBe('')
  })

  it('connects nothing when the person cancels the question', async () => {
    const { question, connected } = createQuestion()
    question.ask(REQUEST, 1)

    question.cancel()
    await question.confirm()

    expect(question.question.value).toBe('')
    expect(connected).toHaveLength(0)
  })

  it('connects nothing on confirm without a pending question', async () => {
    const { question, connected } = createQuestion()

    await question.confirm()

    expect(connected).toHaveLength(0)
  })

  it('connects the requested vault once on a double confirm', async () => {
    const { question, connected } = createQuestion()
    question.ask(REQUEST, 1)

    await Promise.all([question.confirm(), question.confirm()])

    expect(connected).toStrictEqual([REQUEST])
  })
})
