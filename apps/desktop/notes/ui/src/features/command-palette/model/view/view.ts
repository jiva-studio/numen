/**
 * What the palette renders at its current position: the commands offered over
 * the current content, and the groups of the open step.
 *
 * Every value here is derived again from the current state, so a vault that
 * changes under an open step is rendered as it is. Nothing here makes decisions
 * or calls the application: `palette.ts` holds the steps and does that.
 */
import type { PaletteGroup, PaletteItem } from '@numen/workbench'
import { getGroupCommands } from '../../lib/commands/commands'
import type { PendingStep } from '../../lib/step/step'
import type { Command, CommandGroup } from '@/entities/command'
import { COMMAND, type CommandTarget } from '@/shared/model/command'
import { t } from '@/shared/lib/t'
import { createChoiceGroups, createStepGroups } from './stepGroups'
import type { ViewState } from './viewState'

export type { ViewState } from './viewState'

function matchCommandWord(one: Command, word: string): { matches: boolean; found: number } {
  if (word === '') return { matches: true, found: -1 }
  const found = one.text.toLowerCase().indexOf(word)
  if (found >= 0) return { matches: true, found }
  const detailMatches = Boolean(one.detail && one.detail.toLowerCase().includes(word))
  return { matches: detailMatches, found: -1 }
}

/** The view one palette draws, over the state that palette holds. */
export function getPaletteView(state: ViewState) {
  const { runs } = state
  const stepGroups = createStepGroups(state)
  const choices = createChoiceGroups(state)

  /** One command as it is drawn, and nothing where the words typed leave it out. */
  const renderItem = (one: Command, target: CommandTarget, word: string): PaletteItem | null => {
    const { matches, found } = matchCommandWord(one, word)
    if (!matches) return null
    const also = one.also ? state.byId.get(one.also) : undefined
    return {
      id: one.id,
      title: one.text,
      ...(one.detail ? { detail: one.detail } : {}),
      ...(found < 0 ? {} : { at: [{ start: found, end: found + word.length }] }),
      ...(one.keys ? { keys: one.keys } : {}),
      actions: [
        { id: one.id, text: one.text },
        ...(also?.isAvailable(target, runs) ? [{ id: also.id, text: also.text }] : []),
      ],
    }
  }

  const _getSilenceMessage = (target: CommandTarget): string => {
    if (!target.isReady) return t('palette.noVault')
    if (target.path) return t('palette.noneFound')
    return t('palette.noNote')
  }

  /** Every command offered over what is in front, in the groups it holds. */
  const getCommandGroups = (target: CommandTarget, text: string): readonly PaletteGroup[] => {
    const word = text.trim().toLowerCase()
    const listItems = (group: CommandGroup): readonly PaletteItem[] =>
      getGroupCommands(state.commands, group)
        .filter((one) => one.isAvailable(target, runs))
        .map((one) => renderItem(one, target, word))
        .filter((item) => item !== null)

    const note = listItems('note')
    const file = listItems('file')
    const window = listItems('window')
    const settings = listItems('settings')
    const vault = listItems('vault')

    const groups: PaletteGroup[] = []
    if (note.length > 0) {
      groups.push({ id: 'note', title: t('palette.noteGroup'), items: note })
    }
    if (file.length > 0) {
      groups.push({ id: 'file', title: t('palette.fileGroup'), items: file })
    }
    if (window.length > 0) {
      groups.push({ id: 'window', title: t('palette.generalGroup'), items: window })
    }
    if (settings.length > 0) {
      groups.push({ id: 'settings', title: t('common.settings'), items: settings })
    }
    if (vault.length > 0) {
      groups.push({ id: 'vault', title: t('palette.vaultGroup'), items: vault })
    }
    return groups
  }

  /** The vaults of this device, and under them the cloud vaults where the step opens a vault. */
  const getVaultGroups = (step: PendingStep, text: string): readonly PaletteGroup[] => {
    const cloud = step.command.id === COMMAND.openVault ? choices.getCloudGroup(text, step) : null
    return [choices.getVaultsGroup(text, step), ...(cloud ? [cloud] : [])]
  }

  /** What the palette draws at its current position, over the words typed into it. */
  const createGroups = (step: PendingStep | null, target: CommandTarget, text: string) => {
    if (!step) return getCommandGroups(target, text)
    if (step.step === 'name') return [stepGroups.getNamingGroup(step, text)]
    if (step.step === 'arguments') return [stepGroups.getArgumentGroup(step, text)]
    if (step.step === 'note') return [choices.getPickingGroup(step, text)]
    if (step.step === 'items') return stepGroups.getItemGroups(step, text)
    if (step.step === 'vault') return getVaultGroups(step, text)
    if (step.step === 'confirmation') return [stepGroups.getConfirmGroup(step, text)]
    return [stepGroups.getExactlyGroup(step, text)]
  }

  return { createGroups, findTabKind: choices.findTabKind, getVaultAside: choices.getVaultAside }
}
