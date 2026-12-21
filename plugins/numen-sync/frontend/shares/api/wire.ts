import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createAcceptInvitationClient, createShareInvitationClient } from './invitations'
import { createFolderSharesClient, createReceivedSharesClient } from './shares'

/** The clients of folder sharing; only a build with sharing calls this. */
export const createSharingClients = () => ({
  folderShares: createFolderSharesClient(createApi(SERVICE)),
  shareInbox: createReceivedSharesClient(createApi(SERVICE)),
  shareInvitation: createShareInvitationClient(createApi(SERVICE)),
  acceptInvitation: createAcceptInvitationClient(createApi(SERVICE)),
})
