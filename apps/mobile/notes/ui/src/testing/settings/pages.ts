import { createNavigationStack, type NavigationStack } from '@/shared/model/navigationStack'

/** The navigation stack with the pages of the settings opened one after another, the first page when none is named. */
export function createSettingsPages(opened: readonly string[] = []): NavigationStack<string> {
  const stack = createNavigationStack<string>()
  for (const page of opened.length > 0 ? opened : ['root']) stack.push(page)
  return stack
}
