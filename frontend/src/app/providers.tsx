
import { useEffect, useState, type ReactNode } from 'react'
import { ThemeContext } from './theme'

type Theme = 'light' | 'dark'

function getSavedTheme(): Theme {
  try {
    return localStorage.getItem('citadel-theme') === 'dark' ? 'dark' : 'light'
  } catch {
    return 'light'
  }
}

export function AppProviders({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(getSavedTheme)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    try {
      localStorage.setItem('citadel-theme', theme)
    } catch {
      // The current page still uses the selected theme if storage is unavailable.
    }
  }, [theme])

  const toggleTheme = () => {
    setTheme((currentTheme) => currentTheme === 'light' ? 'dark' : 'light')
  }

  return (
    <ThemeContext.Provider value={{ theme, toggleTheme }}>
      {children}
    </ThemeContext.Provider>
  )
}
