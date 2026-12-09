import '@mantine/core/styles.css'
import '@mantine/notifications/styles.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import App from './App'
import { prepareI18n } from './i18n'
import { registerServiceWorker } from './lib/pwa'
import { captureTelegramLaunch } from './lib/telegram'
import { Providers } from './Providers'

// Before any page takes the fragment out of the address bar.
captureTelegramLaunch()

// The boot screen of index.html stays until the texts of the visitor's language are here.
void prepareI18n().then(() =>
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <Providers>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </Providers>
    </StrictMode>,
  ),
)

registerServiceWorker()
