/** What the plugins declare, with the texts of their manifests in the language of the window. */
import {
  getPluginText,
  type CommandAnswers,
  type DeclaredSlotPoint,
  type HandlerDeclaration,
} from '@numen/plugin-host'
import type { DeclaredCommand, DeclaredSlot } from '@/entities/plugin'

const translateAnswers = (pluginId: string, answers: CommandAnswers): CommandAnswers => ({
  keeps: getPluginText(pluginId, answers.keeps, {}),
  retainedNotice: getPluginText(pluginId, answers.retainedNotice, {}),
  action: getPluginText(pluginId, answers.action, {}),
  detail: getPluginText(pluginId, answers.detail, {}),
})

export const translateCommand = (one: DeclaredCommand): DeclaredCommand => ({
  ...one,
  title: getPluginText(one.pluginId, one.title, {}),
  arguments: one.arguments.map((argument) => ({
    ...argument,
    title: getPluginText(one.pluginId, argument.title, {}),
  })),
  ...(one.answers && { answers: translateAnswers(one.pluginId, one.answers) }),
})

export const translateSlot = (one: DeclaredSlot): DeclaredSlot =>
  one.title ? { ...one, title: getPluginText(one.pluginId, one.title, {}) } : one

export const translateSlotPoint = (one: DeclaredSlotPoint): DeclaredSlotPoint => ({
  ...one,
  title: getPluginText(one.pluginId, one.title, {}),
})

export const translateHandler = (one: HandlerDeclaration): HandlerDeclaration => ({
  ...one,
  title: getPluginText(one.pluginId, one.title, {}),
})
