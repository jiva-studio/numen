/**
 * The PDF reader settings, read from the plugin settings and kept current while the plugin is active.
 */
import { reactive } from 'vue'
import type { JsonValue, PluginSettings } from '@numen/plugin-sdk'
import type { Fit } from '../types'

export interface PDFReaderPreferences {
  defaultZoom: Fit
}

const DEFAULT_ZOOM = 'default_zoom'

const isFit = (value: unknown): value is Fit =>
  typeof value === 'string' && (value === 'page' || value === 'width' || value === '100%')

export function readPDFReaderPreferences(
  getSetting?: (key: string) => JsonValue | undefined,
): PDFReaderPreferences {
  const defaultZoom = getSetting?.(DEFAULT_ZOOM)
  return { defaultZoom: isFit(defaultZoom) ? defaultZoom : 'page' }
}

/** The settings every document tab of the plugin reads: read now, and again whenever one of them changes. */
export function createPDFReaderPreferences(context: {
  readonly settings?: PluginSettings | undefined
}): PDFReaderPreferences {
  const getSetting = context.settings?.get.bind(context.settings)
  const preferences = reactive(readPDFReaderPreferences(getSetting))
  context.settings?.onChange(DEFAULT_ZOOM, (value) => {
    preferences.defaultZoom = isFit(value) ? value : 'page'
  })
  return preferences
}
