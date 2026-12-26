
export type SiteRoute =
  | 'home'
  | 'services'
  | 'about'
  | 'careers'
  | 'contact'
  | 'appointment'
  | 'portal'
  | 'not-found'

const routePaths: Record<Exclude<SiteRoute, 'not-found'>, string> = {
  home: '/',
  services: '/services',
  about: '/about',
  careers: '/careers',
  contact: '/contact',
  appointment: '/appointment',
  portal: '/portal',
}

export function resolveRoute(pathname: string): SiteRoute {
  const normalizedPath = pathname.replace(/\/+$/, '') || '/'

  if (normalizedPath === routePaths.home) return 'home'
  if (normalizedPath === routePaths.services) return 'services'
  if (normalizedPath === routePaths.about) return 'about'
  if (normalizedPath === routePaths.careers) return 'careers'
  if (normalizedPath === routePaths.contact) return 'contact'
  if (normalizedPath === routePaths.appointment) return 'appointment'
  if (normalizedPath === routePaths.portal) return 'portal'
  return 'not-found'
}

export function pathForRoute(route: SiteRoute): string {
  return route === 'not-found' ? '/not-found' : routePaths[route]
}
