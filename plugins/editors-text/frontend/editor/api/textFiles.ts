import type { VaultFiles } from '@numen/plugin-sdk'

/** The whole text files of the vault the editor reads and writes. */
export type TextFiles = Pick<VaultFiles, 'readText' | 'writeText'>
