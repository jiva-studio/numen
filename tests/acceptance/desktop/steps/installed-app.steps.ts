import { Given, Then, When } from '../support/bdd.js'
import { isInstallable } from '../drivers/installed-app.js'
import { test } from '../support/test.js'

Given('the latest nightly release of Numen is installed', async ({ person }) => {
  test.skip(!isInstallable(), 'this system has no installer package')
  await person.installedApp.install()
})

When('the person starts the installed application', async ({ person }) => {
  person.installedApp.start()
})

Then('the installed application shows its window', async ({ person }) => {
  await person.installedApp.expectWindow()
})
