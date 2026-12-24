/** The texts of the thanks for a subscription. */
export const WORDS = {
  thankYou: 'Thank you',
  planLine: (name: string): string => `You now have the ${name} plan`,
  renewsOn: (date: string): string => `Renews ${date}`,
  allDevices: 'All your devices',
  numenAgent: 'Numen agent',
  dictation: 'Dictation',
  usage: (multiple: number): string => `${String(multiple)}× usage`,
  done: 'Done',
} as const
