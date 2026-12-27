/**
 * The things the editor cannot know on its own.
 *
 * An address in the text is written for wherever that text lives, and
 * following one is the application's business. So is keeping the text: the
 * editor holds a document and has no place to store it.
 */
import { Facet } from '@codemirror/state'

type Resolve = (address: string) => string
type Open = (address: string) => void
type Save = () => void
type ShowTitle = (isInView: boolean) => void

/** What an address in the text becomes before the window loads it. */
export const addressResolver = Facet.define<Resolve, Resolve>({
  combine: (all) => all[0] ?? ((address) => address),
})

/** Where a drawn link goes when it is clicked. */
export const addressOpener = Facet.define<Open, Open>({
  // A link click does nothing until an opener is configured.
  combine: (all) => all[0] ?? (() => undefined),
})

/** Who is notified that the user requested the text to be saved now. */
export const saveHandler = Facet.define<Save, Save>({
  // A save request does nothing until a handler is configured.
  combine: (all) => all[0] ?? (() => undefined),
})

/** Who is told whether the title of the text is in view. */
export const titleHandler = Facet.define<ShowTitle, ShowTitle>({
  combine: (all) => all[0] ?? (() => undefined),
})
