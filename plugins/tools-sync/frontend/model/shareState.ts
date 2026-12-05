import type { FolderSharesClient } from '../api/shares'
import type { FolderTarget, ShareInvitationClient, ShareRequest } from '../api/invitations'

export interface SharePerson {
  readonly deviceName: string
  readonly fingerprint: string
}

export interface ShareState {
  readonly isLinkAlive: boolean
  readonly request: ShareRequest | undefined
  readonly people: readonly SharePerson[]
}

/** Reads whether the link `linkId` still lives, the request that waits on `target`, and the devices that read it. */
export async function readShareState(
  clients: { readonly invitations: ShareInvitationClient; readonly shares: FolderSharesClient },
  target: FolderTarget,
  linkId: string,
): Promise<ShareState> {
  const [alive, requests, shared] = await Promise.all([
    clients.invitations.listShareInvitations(),
    clients.invitations.listShareRequests(),
    clients.shares.listShares(),
  ])
  const isTarget = (one: FolderTarget): boolean =>
    one.vaultId === target.vaultId && one.folder === target.folder
  return {
    isLinkAlive: alive.some((one) => one.id === linkId),
    request: requests.find(isTarget),
    people: (shared.find(isTarget)?.readers ?? [])
      .filter((one) => one.state === 'active')
      .map((one) => ({ deviceName: one.label, fingerprint: one.fingerprint })),
  }
}
