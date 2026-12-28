/**
 * The commands the palette itself owns. The commands of the features come to the palette from the
 * window that collects them.
 */
import { createWindowCommands } from '../window-commands/windowCommands'
import type { Command } from '@/entities/command'

/** The commands the palette owns, in the order they are drawn. `agent` is the user agent that picks the key chords. */
export const createCommands = (agent: string): readonly Command[] => createWindowCommands(agent)
