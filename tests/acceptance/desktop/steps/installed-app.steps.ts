import { Given, Then, When } from '../support/bdd.js'
import { findInstaller } from '../drivers/installed-app.js'
import { test } from '../support/test.js'

Given('Numen is installed from its installer', ({ person }) => {
  const installer = findInstaller(process.env.NUMEN_INSTALLERS, process.platform)
  test.skip(installer === undefined, 'this run downloaded no installer for this system')
  person.installedApp.install(installer as string)
})

When('the person starts the installed application', ({ person }) => {
  person.installedApp.start()
})

Then('the installed application shows its window', async ({ person }) => {
  await person.installedApp.expectWindow()
})
