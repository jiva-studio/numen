import type { APIRoute } from 'astro'

/**
 * The IndexNow key of the site. Search engines read it from this address to accept the list of pages the deploy
 * sends them; the key is public by design.
 */
export const GET: APIRoute = () =>
  new Response('41ac756eaf5e5576f3d55826a88eccc4', { headers: { 'Content-Type': 'text/plain; charset=utf-8' } })
