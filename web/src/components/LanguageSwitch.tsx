import { useI18n } from '../lib/i18n'

export function LanguageSwitch() {
  const { locale, setLocale } = useI18n()
  const label = locale === 'zh' ? 'Switch to English' : '切换为中文'
  return <button type="button" className="language-switch" onClick={() => setLocale(locale === 'zh' ? 'en' : 'zh')} aria-label={label} title={label}>
    <svg viewBox="0 0 24 24" width="23" height="23" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M3 6h12M9 3v3M6 9c1.3 3.3 3.8 5.7 7 7M13 6c-.7 4.6-3.8 8-8 10M14 21l4-10 4 10M15.3 18h5.4" /></svg>
  </button>
}
