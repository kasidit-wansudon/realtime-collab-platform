import type { RouteLocationNormalizedLoaded } from 'vue-router'

/** Where to go after signing in. Only pages of this site, whatever the address says. */
export function redirectTarget(route: RouteLocationNormalizedLoaded): string {
  const target = String(route.query.redirect ?? '/')
  return target.startsWith('/') && !target.startsWith('//') ? target : '/'
}
