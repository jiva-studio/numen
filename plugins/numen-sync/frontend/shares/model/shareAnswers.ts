import { ref } from 'vue'
import type { FolderSharesClient } from '../api/shares'
import type { FolderTarget, ShareInvitationClient, ShareRequest } from '../api/invitations'
import type { SharePerson } from './shareState'

export interface ShareAnswersOptions {
  readonly invitations: ShareInvitationClient
  readonly shares: FolderSharesClient
  readonly target: FolderTarget
  readonly getRequest: () => ShareRequest | undefined
  readonly getLinkId: () => string
  readonly refresh: () => Promise<void>
  readonly fail: (failure: unknown) => void
}

/** The sharer's answers to the link and to the request it brings; each one refreshes the view and reports a failure once. */
export function createShareAnswers(options: ShareAnswersOptions) {
  const { invitations, shares, target, getRequest, getLinkId, refresh, fail } = options
  const isBusy = ref(false)

  async function answer(work: () => Promise<void>): Promise<void> {
    isBusy.value = true
    try {
      await work()
      await refresh()
    } catch (failure) {
      fail(failure)
    } finally {
      isBusy.value = false
    }
  }

  const answerRequest = (reply: (one: ShareRequest) => Promise<void>): Promise<void> =>
    answer(async () => {
      const request = getRequest()
      if (request !== undefined) await reply(request)
    })

  return {
    isBusy,
    approve: (): Promise<void> =>
      answerRequest((one) => invitations.approveShareRequest(one.requestId, one.fingerprint)),
    decline: (): Promise<void> =>
      answerRequest((one) => invitations.declineShareRequest(one.requestId)),
    revoke: (): Promise<void> => answer(() => invitations.revokeShareInvitation(getLinkId())),
    removeAccess: (person: SharePerson): Promise<void> =>
      answer(() => shares.removeReader({ ...target, fingerprint: person.fingerprint })),
  }
}
