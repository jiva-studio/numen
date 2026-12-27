import { Given, When } from '../support/bdd.js'

Given('the person paid for a subscription that ended {int} days ago', async ({ person }, daysAgo: number) => {
  await person.sync.expectFirstSweep()
  await person.subscription.startPastPurchase(daysAgo)
})

Given('the operator grants temporary writes to prepare the old vault', async ({ person }) => {
  await person.sync.grantTemporaryWrites()
})

When('the sync server removes the vaults whose retention ended', async ({ person }) => {
  await person.sync.sweepExpiredSubscription(person.subscription.getPurchasedSubscriptionId())
})
