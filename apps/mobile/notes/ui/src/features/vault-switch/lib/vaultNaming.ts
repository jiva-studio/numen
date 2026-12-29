import type { FloatingBarWords } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/** The name the field at the foot of the screen asks for: of a vault to make, or of the vault now called `name`. */
export interface VaultNaming {
  readonly kind: 'new' | 'rename'
  readonly name: string
  readonly apply: (name: string) => void
}

/** The button over the field: its label, and whether the name typed can be given. */
export interface NamingButton {
  readonly text: string
  readonly canApply: boolean
}

/** The button for the name typed. A vault to make has none until a name is typed. */
export function getNamingButton(naming: VaultNaming, typed: string): NamingButton | undefined {
  const name = typed.trim()
  if (naming.kind === 'new') {
    return name === '' ? undefined : { text: t('vaults.createNamed', { name }), canApply: true }
  }
  const canApply = name !== '' && name !== naming.name
  return { text: canApply ? t('vaults.renameTo', { name }) : t('vaults.rename'), canApply }
}

/** The words of the field while it asks for the name of a vault. */
export function getNamingWords(): Pick<
  FloatingBarWords,
  'search' | 'searchPlaceholder' | 'closeSearch' | 'searchEnterKey'
> {
  return {
    search: t('vaults.enterName'),
    searchPlaceholder: t('vaults.enterName'),
    closeSearch: t('common.back'),
    searchEnterKey: 'done',
  }
}
