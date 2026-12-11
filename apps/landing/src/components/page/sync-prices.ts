/** The Paddle prices of the Numen Sync plans in each Paddle environment. Production needs the ids of the live account here. */
import type { PaddleEnvironment } from '../../scripts/paddle'

export type PlanId = 'gb10' | 'gb100' | 'gb250'

export interface PlanPrices {
  monthly: string
  yearly: string
}

const PRICE_IDS: Readonly<Record<PaddleEnvironment, Readonly<Record<PlanId, PlanPrices>>>> = {
  sandbox: {
    gb10: { monthly: 'pri_01m9jscy03s4rp4vz4ta4nnjh0', yearly: 'pri_01m9jscy4mhye3btc8nwzqvde1' },
    gb100: {
      monthly: 'pri_01m9jscyfq67wjz8s1h2hqgsfy',
      yearly: 'pri_01m9jscymhtxwa430ct4bgzsbc',
    },
    gb250: {
      monthly: 'pri_01m9jscyyzg858tryy9pftx539',
      yearly: 'pri_01m9jscz3hgdpqff6tg8n3x6ts',
    },
  },
  production: {
    gb10: { monthly: '', yearly: '' },
    gb100: { monthly: '', yearly: '' },
    gb250: { monthly: '', yearly: '' },
  },
}

const CLIENT_TOKEN_PREFIX: Readonly<Record<PaddleEnvironment, string>> = {
  sandbox: 'test_',
  production: 'live_',
}

/** Returns the price ids of a plan, and fails the build when the environment has none for it. */
export function getPlanPrices(environment: PaddleEnvironment, plan: PlanId): PlanPrices {
  const prices = PRICE_IDS[environment][plan]
  if (!prices.monthly.startsWith('pri_') || !prices.yearly.startsWith('pri_')) {
    throw new Error(
      `The Paddle ${environment} environment has no price ids for the plan ${plan} in src/components/page/sync-prices.ts`,
    )
  }
  return prices
}

/** Fails the build when the client token belongs to the other Paddle environment. */
export function checkClientToken(environment: PaddleEnvironment, token: string): void {
  if (!token.startsWith(CLIENT_TOKEN_PREFIX[environment])) {
    throw new Error(
      `PUBLIC_PADDLE_CLIENT_TOKEN is not a client token of the Paddle ${environment} environment`,
    )
  }
}
