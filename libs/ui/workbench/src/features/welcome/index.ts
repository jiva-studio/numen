/** The screen a window opens on: the vaults it lists and the ways in it offers. */
export { default as WelcomePage } from './ui/WelcomePage.vue'
export { getVaultForKey } from './lib/letters'
export { splitVaultName } from './lib/vaultIcon'
export type { VaultRow, WelcomeAction } from './model/welcome'
