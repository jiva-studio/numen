/** The ids of the plugins the build put into the page package, from `import.meta.env.VITE_NUMEN_PLUGINS`. */
export function readShippedPluginIds(): readonly string[] {
  const listed: unknown = import.meta.env.VITE_NUMEN_PLUGINS
  if (typeof listed !== 'string') return []
  const ids: unknown = JSON.parse(listed)
  return Array.isArray(ids) ? ids.filter((id): id is string => typeof id === 'string') : []
}
