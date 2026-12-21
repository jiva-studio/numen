import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createSubscriptionClient } from './subscription'

export const subscriptionClient = createSubscriptionClient(createApi(SERVICE))
