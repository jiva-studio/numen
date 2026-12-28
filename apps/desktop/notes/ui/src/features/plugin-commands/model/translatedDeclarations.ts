/** What the plugins declare, with the texts of their manifests in the language of the window. */
import {
  getCommandAnswerKey,
  getCommandArgumentTitleKey,
  getCommandTitleKey,
  getHandlerTitleKey,
  getSlotPointTitleKey,
  getSlotTitleKey,
} from '@numen/core-client'
import {
  getManifestText,
  type CommandAnswers,
  type DeclaredSlotPoint,
  type HandlerDeclaration,
} from '@numen/plugin-host'
import type { DeclaredCommand, DeclaredSlot } from '@/entities/plugin'

const translateAnswers = (
  { pluginId, id }: DeclaredCommand,
  answers: CommandAnswers,
): CommandAnswers => {
  const getText = (field: keyof CommandAnswers) =>
    getManifestText(pluginId, getCommandAnswerKey(id, field), answers[field])
  return {
    keeps: getText('keeps'),
    retainedNotice: getText('retainedNotice'),
    action: getText('action'),
    detail: getText('detail'),
  }
}

export const translateCommand = (one: DeclaredCommand): DeclaredCommand => ({
  ...one,
  title: getManifestText(one.pluginId, getCommandTitleKey(one.id), one.title),
  arguments: one.arguments.map((argument) => ({
    ...argument,
    title: getManifestText(
      one.pluginId,
      getCommandArgumentTitleKey(one.id, argument.name),
      argument.title,
    ),
  })),
  ...(one.answers && { answers: translateAnswers(one, one.answers) }),
})

export const translateSlot = (one: DeclaredSlot): DeclaredSlot => {
  if (!one.title) return one
  const key = getSlotTitleKey(one.slot, one.command ?? one.view ?? one.submenu ?? '')
  return { ...one, title: getManifestText(one.pluginId, key, one.title) }
}

export const translateSlotPoint = (one: DeclaredSlotPoint): DeclaredSlotPoint => ({
  ...one,
  title: getManifestText(one.pluginId, getSlotPointTitleKey(one.slot), one.title),
})

export const translateHandler = (one: HandlerDeclaration): HandlerDeclaration => ({
  ...one,
  title: getManifestText(one.pluginId, getHandlerTitleKey(one.command), one.title),
})
