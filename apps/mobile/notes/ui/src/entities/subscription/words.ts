/** The words of the subscription of Numen Account. */
export const WORDS = {
  pricePerMonth: (price: string): string => `${price} / month`,
  pricePerYear: (price: string): string => `${price} / year`,
} as const
