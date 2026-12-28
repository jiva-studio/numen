import type { PluginSettingOption } from '@/entities/settings'

const getBase = (tag: string): string => tag.split('-')[0]?.toLowerCase() ?? ''

/**
 * The option closest to the language of the device: the same tag, then the same language, then
 * English. It is undefined where no option matches.
 */
export function findSpokenLanguage(
  device: string,
  options: readonly Pick<PluginSettingOption, 'value'>[],
): string | undefined {
  const tags = options.map((one) => one.value)
  const base = getBase(device)
  return (
    tags.find((tag) => tag.toLowerCase() === device.toLowerCase()) ??
    tags.find((tag) => tag.toLowerCase() === base) ??
    tags.find((tag) => getBase(tag) === base) ??
    tags.find((tag) => tag === 'en')
  )
}
