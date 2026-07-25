import 'react-i18next'
import type { Resources } from './ru'

// Gives `t('nav.dashboard')` autocomplete and turns typos into build errors.
declare module 'react-i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: Resources }
  }
}
