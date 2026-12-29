/** The calls about the list of the vaults, answered over the vaults the core of the phone screen keeps in memory. */
import { NOTE_ERROR_CODE } from '@numen/core-client'
import type { CoreAnswers } from '@numen/core-client/testing'

/** The vaults of the phone, which the calls change, and the one the phone shows. */
interface PhoneVaults {
  readonly vaults: { readonly id: string; name: string }[]
  readonly addVault: (name: string) => string
  readonly isOpenFailing: boolean
  readonly getOpenId: () => string
  readonly setOpenId: (id: string) => void
}

export function createVaultsService({
  vaults,
  addVault,
  isOpenFailing,
  getOpenId,
  setOpenId,
}: PhoneVaults): NonNullable<CoreAnswers['vaultsService']> {
  return {
    listVaults: () => ({
      vaults: vaults.map(({ id, name }) => ({ id, name, path: `/phone/${name}` })),
    }),
    openVault: ({ id }) => {
      if (isOpenFailing) return { error: NOTE_ERROR_CODE.UNREADABLE }
      setOpenId(id)
      return {}
    },
    addVault: ({ name, path }) => ({ vault: { id: addVault(name), name, path } }),
    renameVault: ({ id, name }) => {
      const renamed = vaults.find((vault) => vault.id === id)
      if (!renamed) return { error: NOTE_ERROR_CODE.NOT_FOUND }
      renamed.name = name
      return {}
    },
    removeVault: ({ id }) => {
      const index = vaults.findIndex((vault) => vault.id === id)
      if (index < 0 || id === getOpenId()) return { error: NOTE_ERROR_CODE.INVALID }
      vaults.splice(index, 1)
      return {}
    },
  }
}
