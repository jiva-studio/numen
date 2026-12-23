const SUBSCRIPTIONS = 'https://play.google.com/store/account/subscriptions'

/**
 * The address of the page of Google Play where the person manages the subscription of the product, or of all their
 * subscriptions when the product is not known (empty).
 */
export function getManageAddress(productId: string): string {
  if (productId === '') return SUBSCRIPTIONS
  return `${SUBSCRIPTIONS}?sku=${encodeURIComponent(productId)}&package=md.numen.notes`
}
