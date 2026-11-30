import { Given, Then, When } from '../support/bdd.js'
import { isInstallable } from '../drivers/installed-app.js'
import { test } from '../support/test.js'

Given('the latest nightly release of Numen is installed', async ({ installedApp }) => {
  test.skip(!isInstallable(), 'this system has no installer package')
  await installedApp.install()
})

When('the person starts the installed application', async ({ installedApp }) => {
  installedApp.start()
})

Then('the installed application shows its window', async ({ installedApp }) => {
  await installedApp.expectWindow()
})
