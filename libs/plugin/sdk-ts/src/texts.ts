import type { JsonObject } from './json'
import type { Failure, Result } from '@numen/result'

// TextKind is what a text version is, as the plugin that makes it names it. The core
// compares it as an opaque string.
type TextKind = string

// Selector locates a segment in the file its text was made from (W3C Web Annotation selector). The
// core stores it as is and returns it with search hits; the plugin that made the text and the view
// that opens the file agree on its keys.
export type Selector = JsonObject

// TextSegment is one segment of a version's text. `heading` is the heading the segment opens, and
// absent for a segment inside one.
export interface TextSegment {
  readonly text: string
  readonly heading?: string
  readonly selector?: Selector
  /** Recognition score and the byte length of the recognized prefix, before separators. */
  readonly lineConfidence?: { readonly length: number; readonly score: number }
}

// TextVersionId names a version among the versions of one file: the plugin id and its key, joined
// by "/".
export type TextVersionId = string

// TextSourceProperty is a frontmatter property of a note that a text version was made from: the key
// and its string value.
interface TextSourceProperty {
  readonly key: string
  readonly value: string
}

// TextVersion is the host's record of one text of a file. `sourceVersionId` is empty for a version
// made from the file itself or from a note property. `sourceProperty` is set for a version made from
// a property of the note, and the version is live while the note holds the key as that string.
// `isPartial` is true while the plugin is still making the text.
export interface TextVersion {
  readonly id: TextVersionId
  readonly path: string
  readonly pluginId: string
  readonly key: string
  readonly sourceVersionId: TextVersionId
  readonly sourceProperty?: TextSourceProperty
  readonly kind: TextKind
  readonly isPartial: boolean
  readonly createTime: Date
}

// LiveText is the live version of a file and its segments.
export interface LiveText {
  readonly version: TextVersion
  readonly segments: readonly TextSegment[]
}

// TextErrorCode is why an edit was not recorded: the source version is not there, or the segments
// are not valid, or the plugin lacks the permission to write.
export type TextErrorCode = 'notFound' | 'invalid' | 'permissionDenied'

// VaultTexts is what a view reads of the text versions of the vault shown in the
// window, and how it saves a user edit.
export interface VaultTexts {
  // The live version of a file and its segments, and null where none is live.
  readLiveText(path: string): Promise<LiveText | null>
  // Records a user edit as a new version derived from `sourceVersionId`, made by the
  // plugin whose view is being edited. The new version becomes the live one.
  createEdit(
    path: string,
    sourceVersionId: TextVersionId,
    segments: readonly TextSegment[],
  ): Promise<Result<TextVersion, Failure<TextErrorCode>>>
}
