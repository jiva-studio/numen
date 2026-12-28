/**
 * What a command step draws while it prompts: a name to enter, the notes or
 * vaults to choose from, a list the window holds, and the two answers of a
 * confirmation.
 *
 * Nothing here makes decisions or calls the application: `palette.ts` holds the
 * steps and does that.
 */
import { splitLeadingEmoji } from '@numen/ui'
import type { PaletteGroup, PaletteItem } from '@numen/workbench'
import { formatVaultSize, getCloudRowId, type CloudVault, type Vault } from '@/entities/vault'
import { getPrompt, type PendingStep } from '../../lib/step/step'
import type { StepRow } from '../../types'
import { t } from '@/shared/lib/t'
import type { ConfirmWords, RetypeWords } from '@/entities/command'
import type { NameMatch } from '../search/search'
import type { ViewState } from './viewState'

/** The ending of the id of the choice that leaves a confirmation without running the command. */
export const KEEP_SUFFIX = ':keep'

function getNamingGroup(step: PendingStep, text: string): PaletteGroup {
  const name = text.trim()
  return {
    id: 'naming',
    title: t('palette.name'),
    items: name
      ? [
          {
            id: step.command.id,
            title: t('palette.nameItAs', { name }),
            actions: [{ id: step.command.id, text: t('palette.nameIt') }],
          },
        ]
      : [],
    silence: t('palette.name'),
  }
}

function getArgumentGroup(step: PendingStep, text: string): PaletteGroup {
  const prompt = getPrompt(step)
  const value = text.trim()
  const title = prompt?.title ?? ''
  const createItem = (itemTitle: string, action: string): PaletteItem => ({
    id: step.command.id,
    title: itemTitle,
    actions: [{ id: step.command.id, text: action }],
  })
  let items: PaletteItem[] = []
  if (value) {
    items = [createItem(`${title}: ${t('palette.quoted', { name: value })}`, t('palette.set'))]
  } else if (prompt && !prompt.isRequired) {
    items = [createItem(t('palette.clearValue', { title }), t('palette.clear'))]
  }
  return { id: 'arguments', title, items, silence: title }
}

function getRowItem(one: StepRow, word: string, command: string): PaletteItem | null {
  const found = word === '' ? -1 : one.title.toLowerCase().indexOf(word)
  if (word !== '' && found < 0) return null
  return {
    id: one.id,
    title: one.title,
    ...(found < 0 ? {} : { at: [{ start: found, end: found + word.length }] }),
    ...(one.detail ? { detail: one.detail } : {}),
    ...(one.isDisabled ? { isDisabled: true } : {}),
    actions: [{ id: command, text: t('palette.select') }],
  }
}

function getVaultAside(one: Vault, showingId: string): string {
  const marks: string[] = []
  if (one.isMissing) {
    marks.push(t('palette.missing'))
  } else if (one.id === showingId) {
    marks.push(t('palette.current'))
  }
  if (one.isReadOnly) marks.push(t('palette.readOnly'))
  return marks.join(', ')
}

function getConfirmGroup(step: PendingStep, text: string, label: string): PaletteGroup {
  const word = text.trim().toLowerCase()
  const {
    keeps = '',
    retainedNotice = '',
    action = '',
    detail = '',
  }: Partial<ConfirmWords> = step.command.answers ?? {}
  const { item } = step
  const asked = `${action} ${item ? t('palette.quoted', { name: item.title }) : label}`
  const askedDetail = item?.detail ? `${detail} ${item.detail}`.trim() : detail
  const answers: readonly (readonly [string, PaletteItem])[] = [
    [
      keeps,
      {
        id: `${step.command.id}${KEEP_SUFFIX}`,
        title: keeps,
        detail: retainedNotice,
        actions: [{ id: `${step.command.id}${KEEP_SUFFIX}`, text: keeps }],
      },
    ],
    [
      action,
      {
        id: step.command.id,
        title: asked,
        detail: askedDetail,
        actions: [{ id: step.command.id, text: action }],
      },
    ],
  ]
  return {
    id: 'asking',
    title: t('palette.confirm'),
    items: answers
      .filter(([itemText]) => itemText.toLowerCase().includes(word))
      .map(([, item]) => item),
    silence: t('palette.choose'),
  }
}

function getExactlyGroup(step: PendingStep, text: string, title: string): PaletteGroup {
  const { action = '', detail = '' }: Partial<RetypeWords> = step.command.warns ?? {}
  return {
    id: 'exactly',
    title: t('vault.cannotUndo'),
    items: [
      {
        id: step.command.id,
        title: `${action} ${t('palette.quoted', { name: title })}`,
        detail,
        isDisabled: text.trim() !== title,
        actions: [{ id: step.command.id, text: action }],
      },
    ],
  }
}

function createPickingGroup(
  step: PendingStep,
  found: readonly NameMatch[],
  text: string,
  meta: { isWorking: boolean; failureMessage: string },
): PaletteGroup {
  const observed = new Set<string>()
  const items: PaletteItem[] = []
  for (const one of found) {
    if (observed.has(one.path)) continue
    observed.add(one.path)
    items.push({
      id: one.path,
      title: one.title || one.path,
      ...(one.heading ? {} : { at: one.at }),
      actions: [{ id: step.command.id, text: t('palette.showNote') }],
    })
  }
  return {
    id: 'picking',
    title: t('palette.names'),
    items,
    isWorking: meta.isWorking,
    silence:
      meta.failureMessage || (text.trim() ? t('palette.noneFound') : t('palette.searchNotes')),
  }
}

function createVaultsGroup(
  recognized: readonly Vault[],
  step: PendingStep,
  meta: { text: string; showing: string; isWorking: boolean; failureMessage: string },
): PaletteGroup {
  const word = meta.text.trim().toLowerCase()
  const items: PaletteItem[] = recognized
    .filter((one) => one.name.toLowerCase().includes(word))
    .map((one) => {
      const why = getVaultAside(one, meta.showing)
      return {
        id: one.id,
        title: splitLeadingEmoji(one.name).label,
        detail: why ? `${why} · ${one.path}` : one.path,
        ...(why ? { isDisabled: true } : {}),
        actions: [{ id: step.command.id, text: step.command.text }],
      }
    })
  return {
    id: 'vaults',
    title: t('palette.vaults'),
    items,
    isWorking: meta.isWorking,
    silence: meta.failureMessage || t('palette.noneFound'),
  }
}

/** What the groups of the steps that prompt or confirm read. */
export type StepGroupsState = Pick<ViewState, 'lists' | 'getStepTitle' | 'getStepLabel'>

/** What the groups of the steps that choose a note or a vault read. */
export type ChoiceGroupsState = Pick<
  ViewState,
  | 'found'
  | 'known'
  | 'showing'
  | 'isWorking'
  | 'failureMessage'
  | 'getCloudVaults'
  | 'getCloudProblem'
>

/** The groups of the steps that ask for a name, an argument, an item or a confirmation. */
export function createStepGroups(state: StepGroupsState) {
  const { lists } = state

  const getItemGroups = (step: PendingStep, text: string): readonly PaletteGroup[] => {
    const word = text.trim().toLowerCase()
    return lists.getStepGroups(step.command.id, text).map((group) => ({
      id: group.id,
      title: group.title,
      items: group.items
        .map((one) => getRowItem(one, word, step.command.id))
        .filter((item) => item !== null),
      silence: group.silence ?? t('palette.noneFound'),
    }))
  }

  return {
    getNamingGroup,
    getArgumentGroup,
    getItemGroups,
    getConfirmGroup: (step: PendingStep, text: string) =>
      getConfirmGroup(step, text, state.getStepLabel(step)),
    getExactlyGroup: (step: PendingStep, text: string) =>
      getExactlyGroup(step, text, state.getStepTitle(step)),
  }
}

/** The groups of the steps that choose a note or a vault, over what the search found. */
export function createChoiceGroups(state: ChoiceGroupsState) {
  const {
    found,
    known,
    showing,
    isWorking,
    failureMessage,
    getCloudVaults,
    getCloudProblem,
  } = state

  const findTabKind = (id: string): string | null => {
    const note = found.value.find((one) => one.path === id)
    return note ? (note.tabKind ?? '') : null
  }

  const getPickingGroup = (step: PendingStep, text: string): PaletteGroup =>
    createPickingGroup(step, found.value, text, {
      isWorking: isWorking.value,
      failureMessage: failureMessage.value,
    })

  const getVaultsGroup = (text: string, step: PendingStep): PaletteGroup =>
    createVaultsGroup(known.value, step, {
      text,
      showing: showing.value,
      isWorking: isWorking.value,
      failureMessage: failureMessage.value,
    })

  const getCloudGroup = (text: string, step: PendingStep): PaletteGroup | null =>
    createCloudGroup(getCloudVaults?.() ?? [], step, {
      text,
      problem: getCloudProblem?.() ?? '',
    })

  return {
    getPickingGroup,
    getVaultsGroup,
    getCloudGroup,
    findTabKind,
    getVaultAside: (one: Vault) => getVaultAside(one, showing.value),
  }
}

function createCloudGroup(
  cloud: readonly CloudVault[],
  step: PendingStep,
  meta: { text: string; problem: string },
): PaletteGroup | null {
  if (cloud.length === 0 && meta.problem !== '') {
    return { id: 'cloud', title: t('palette.cloudGroup'), items: [], silence: meta.problem }
  }
  const word = meta.text.trim().toLowerCase()
  const items: PaletteItem[] = cloud
    .filter((one) => one.name.toLowerCase().includes(word))
    .map((one) => ({
      id: getCloudRowId(one.remoteId),
      title: one.name,
      detail: formatVaultSize(one.sizeBytes),
      actions: [{ id: step.command.id, text: step.command.text }],
    }))
  return items.length === 0 ? null : { id: 'cloud', title: t('palette.cloudGroup'), items }
}
