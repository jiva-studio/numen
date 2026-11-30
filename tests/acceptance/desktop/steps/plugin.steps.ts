import type { DataTable } from 'playwright-bdd'
import { Given, Then, When } from '../support/bdd.js'

const STATES = ['enabled', 'disabled']

Given('the plugins have the following states:', async ({ person }, plugins: DataTable) => {
  for (const { plugin, state } of plugins.hashes()) {
    if (plugin === undefined || state === undefined || !STATES.includes(state)) {
      throw new Error('every row of the plugins has a plugin and a state, "enabled" or "disabled"')
    }
    if (state === 'enabled') await person.plugin.enable(plugin)
    else await person.plugin.disable(plugin)
  }
})

When('the person disables the plugin {string}', async ({ person }, name: string) => {
  await person.plugin.disable(name)
})

When('the person enables the plugin {string}', async ({ person }, name: string) => {
  await person.plugin.enable(name)
})

Then('the plugin {string} is enabled', async ({ person }, name: string) => {
  await person.plugin.expectEnabled(name, true)
})

Then('the plugin {string} is disabled', async ({ person }, name: string) => {
  await person.plugin.expectEnabled(name, false)
})
