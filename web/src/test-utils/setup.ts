// Runs before every test file: load the real i18n resources in English so
// components render the same labels the tests look for.
import i18n from '@/i18n'

await i18n.changeLanguage('en')
