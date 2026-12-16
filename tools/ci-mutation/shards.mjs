#!/usr/bin/env node
/**
 * The matrix of the nightly workflow: one entry per shard of each target, or
 * of the one target named. Package patterns given with a Go target make one
 * shard that mutates the packages they match.
 *
 *   node shards.mjs [target|all] [packages]   prints `matrix=[...]`
 */
import { getTarget, getTargets, parsePackages } from './targets.mjs'

export const listShards = (name = 'all', packages = []) => {
  if (packages.length > 0) {
    const target = getTarget(name)
    if (target.kind !== 'go') throw new Error(`packages apply to Go targets only, not ${name}`)
    const { kind, at } = target
    return [{ target: name, kind, at, shard: '1/1', name, packages: packages.join(' ') }]
  }
  return (name === 'all' ? getTargets() : [getTarget(name)]).flatMap((target) =>
    Array.from({ length: target.shards }, (_, at) => ({
      target: target.name,
      kind: target.kind,
      at: target.at,
      shard: `${at + 1}/${target.shards}`,
      name: target.shards > 1 ? `${target.name}-${at + 1}-of-${target.shards}` : target.name,
    })),
  )
}

if (process.argv[1] === new URL(import.meta.url).pathname) {
  const name = process.argv[2] || 'all'
  console.log(`matrix=${JSON.stringify(listShards(name, parsePackages(process.argv[3])))}`)
  console.log(
    `targets=${JSON.stringify(name === 'all' ? getTargets().map((one) => one.name) : [name])}`,
  )
}
