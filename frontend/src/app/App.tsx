import { useEffect } from 'react'
import AdminDashboard from '../pages/AdminDashboard'
import PublicSite from '../pages/PublicSite'
import { AppProviders } from './providers'
import { resolveRoute } from './router'

let lastTrackedPageView = ''

function App() {
  const route = resolveRoute(window.location.pathname)

  useEffect(() => {
    const localAnalyticsEnabled = import.meta.env.DEV || import.meta.env.VITE_LOCAL_ANALYTICS === 'true'
    if (!localAnalyticsEnabled || route === 'portal' || route === 'admin' || route === 'not-found') return

    const pagePath = route === 'home' || route === 'appointment' ? '/' : `/${route}`
    const currentPageView = `${window.location.pathname}:${window.performance.timeOrigin}`
    if (lastTrackedPageView === currentPageView) return
    lastTrackedPageView = currentPageView
    void fetch('/api/analytics/pageview', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ pagePath }),
    }).catch((error: unknown) => {
      console.warn('Local page-view analytics could not be recorded.', error)
    })
  }, [route])

  return (
    <AppProviders>
      {route === 'portal' || route === 'admin'
        ? <AdminDashboard allowLocalAdminToken={route === 'admin'} />
        : <PublicSite route={route} />}
    </AppProviders>
  )
}

export default App
