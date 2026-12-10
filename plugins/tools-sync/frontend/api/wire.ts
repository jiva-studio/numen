/**
 * The clients of the services of the plugin's backend bound to the plugin's own API.
 */
import { createApi } from '@numen/plugin-sdk'
import { createAcceptInvitationClient, createShareInvitationClient } from './invitations'
import { createFolderSharesClient, createReceivedSharesClient } from './shares'
import { createAccountClient } from './account'
import { createSubscriptionClient } from './subscription'
import { createStatusClient, createVaultsClient, SERVICE } from './vaults'

export const vaultsClient = createVaultsClient(createApi(SERVICE))
export const statusClient = createStatusClient(createApi(SERVICE))
export const subscriptionClient = createSubscriptionClient(createApi(SERVICE))
export const accountClient = createAccountClient(createApi(SERVICE))

/** The clients of folder sharing; only a build with sharing calls this. */
export const createSharingClients = () => ({
  folderShares: createFolderSharesClient(createApi(SERVICE)),
  shareInbox: createReceivedSharesClient(createApi(SERVICE)),
  shareInvitation: createShareInvitationClient(createApi(SERVICE)),
  acceptInvitation: createAcceptInvitationClient(createApi(SERVICE)),
})
