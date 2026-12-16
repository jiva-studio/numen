/**
 * What the palette draws: the groups of the current step, and the kind and icon of a row.
 */
import { computed, type Component } from 'vue'
import { Folder } from '@lucide/vue'
import { splitLeadingEmoji } from '@numen/ui'
import type { Vault } from '@/entities/vault'
import { findIcon } from '@/shared/model/command'
import { getPaletteView } from '../view/view'
import type { CommandPaletteDeps, PaletteSession } from './session'

export function usePaletteView(
  deps: Pick<CommandPaletteDeps, 'words' | 'runs' | 'lists' | 'core'>,
  session: PaletteSession,
) {
  const { state, steps, on, rows } = session
  const { getCommands, byId } = rows

  const draws = getPaletteView({
    words: deps.words,
    get commands() {
      return getCommands()
    },
    get byId() {
      return byId.value
    },
    runs: deps.runs,
    lists: deps.lists,
    found: state.results.found,
    known: state.results.known,
    showing: state.results.showing,
    getCloudVaults: () => deps.core.cloudVaults?.list.value ?? [],
    getCloudProblem: () => deps.core.cloudVaults?.problem.value ?? '',
    isWorking: state.results.isWorking,
    failureMessage: state.results.failureMessage,
    getStepTitle: steps.naming.getStepTitle,
    getStepLabel: steps.naming.getStepLabel,
  })

  const groups = computed(() => draws.createGroups(steps.here.value, on.value, state.typed.value))

  /** The icon a command declares, and nothing for one that declares none. */
  const findCommandIcon = (id: string): Component | null => byId.value.get(id)?.icon ?? null

  /** The icon drawn on each item of the step that lists items, or a vault of this device; none outside those steps. */
  const findItemIcon = (): Component | null => {
    const step = steps.here.value
    if (step?.step === 'vault') return Folder
    if (step?.step !== 'items') return null
    return step.command.icon ?? findIcon(step.command.id)
  }

  /** The emoji a vault of the step lists starts its name with, drawn in place of the folder icon; empty for any other row. */
  const findItemEmoji = (id: string): string => {
    if (steps.here.value?.step !== 'vault') return ''
    const one = state.results.known.value.find((vault) => vault.id === id)
    return one ? splitLeadingEmoji(one.name).emoji : ''
  }

  /** Whether the vault is shown aside, and cannot be chosen. */
  const isVaultAside = (vault: Vault): boolean => Boolean(draws.getVaultAside(vault))

  return {
    groups,
    findTabKind: draws.findTabKind,
    findCommandIcon,
    findItemIcon,
    findItemEmoji,
    isVaultAside,
  }
}
