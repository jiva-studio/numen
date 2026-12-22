/** The Paddle prices of the Numen plans and the Paddle customer portal in each Paddle environment. */
import type { PaddleEnvironment } from '../../scripts/paddle'

export type PlanId = 'light' | 'plus' | 'max' | 'ultra'

export interface PlanPrices {
  monthly: string
  yearly: string
}

const PRICE_IDS: Readonly<Record<PaddleEnvironment, Readonly<Record<PlanId, PlanPrices>>>> = {
  sandbox: {
    light: { monthly: 'pri_01m9jscy03s4rp4vz4ta4nnjh0', yearly: 'pri_01m9jscy4mhye3btc8nwzqvde1' },
    plus: {
      monthly: 'pri_01m9jscyfq67wjz8s1h2hqgsfy',
      yearly: 'pri_01m9jscymhtxwa430ct4bgzsbc',
    },
    max: {
      monthly: 'pri_01m9jscyyzg858tryy9pftx539',
      yearly: 'pri_01m9jscz3hgdpqff6tg8n3x6ts',
    },
    ultra: {
      monthly: 'pri_01maespbzvcgc699791xy58mzp',
      yearly: 'pri_01maespc4dk4s05mp6zbtafv8d',
    },
  },
  production: {
    light: { monthly: 'pri_01m9kcx882wy43genw4hdbds6k', yearly: 'pri_01m9kcx8ch63fx8zffde4bx9k4' },
    plus: {
      monthly: 'pri_01m9kcx8qw37zfxwx3se3qvadv',
      yearly: 'pri_01m9kcx8w7wpw9eq1y735mmw5x',
    },
    max: {
      monthly: 'pri_01m9kcx974vs2v7fb91a6rc6d9',
      yearly: 'pri_01m9kcx9brx0zvnsvnqewe481t',
    },
    ultra: {
      monthly: 'pri_01maeszw7kchtr5a76n5jqpsc4',
      yearly: 'pri_01maeszwdr0fh5f8bmbg0c69n1',
    },
  },
}

const CUSTOMER_PORTAL: Readonly<Record<PaddleEnvironment, string>> = {
  sandbox: 'https://sandbox-customer-portal.paddle.com/cpl_01m9jryyn6wcyge0gxecq90489',
  production: 'https://customer-portal.paddle.com/cpl_01m9fvew7xvxmbp2wa5rqj0abe',
}

/** Returns the Paddle customer portal of the environment, where a buyer manages a subscription. */
export function getCustomerPortalUrl(environment: PaddleEnvironment): string {
  return CUSTOMER_PORTAL[environment]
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
      `The Paddle ${environment} environment has no price ids for the plan ${plan} in src/components/page/syncPrices.ts`,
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
