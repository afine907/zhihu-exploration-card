import React from 'react'
import ReactDOM from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { MotionConfig } from 'motion/react'
import { App } from './App'
import { LanguageProvider } from './lib/i18n'
import './styles.css'
import './editorial.css'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <BrowserRouter>
      {/* 系统开启「减弱动态」时，Motion 自动只保留透明度过渡 */}
      <MotionConfig reducedMotion="user">
        <LanguageProvider><App /></LanguageProvider>
      </MotionConfig>
    </BrowserRouter>
  </React.StrictMode>,
)
