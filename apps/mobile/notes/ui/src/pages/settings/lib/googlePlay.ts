/**
 * The address of the page of Google Play where the person manages the subscription of the product, or `subscriptionsUrl`,
 * the page of all their subscriptions, when the product is not known (empty).
 */
export function getManageAddress(subscriptionsUrl: string, productId: string): string {
  if (productId === '') return subscriptionsUrl
  return `${subscriptionsUrl}?sku=${encodeURIComponent(productId)}&package=md.numen.notes`
}
