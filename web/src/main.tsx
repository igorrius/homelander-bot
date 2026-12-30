import '@mantine/core/styles.css'
import '@mantine/notifications/styles.css'
import '@mantine/spotlight/styles.css'
import './app.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import App from './App'
import { prepareI18n } from './i18n'
import { installBackClosesDialogs } from './lib/closeOnBack'
import { installOneWindow } from './lib/oneWindow'
import { installOutageGuards } from './lib/outage'
import { registerServiceWorker } from './lib/pwa'
import { installStaleReleaseHandler } from './lib/staleBuild'
import { captureTelegramLaunch } from './lib/telegram'
import { installVisualViewportBridge } from './lib/viewport'
import { Providers } from './Providers'

// An app left open across a release reloads instead of going blank (see staleBuild).
installStaleReleaseHandler()

// Dropdowns move out from under the phone keyboard (see viewport).
installVisualViewportBridge()

// The phone's back button closes an open dialog first (see closeOnBack).
installBackClosesDialogs()

// Back from a document returns to the page it was opened from (see oneWindow).
installOneWindow()

// An update of the service never loses what was typed (see outage).
installOutageGuards()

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
