import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './styles.css'
import App from './App.tsx'
import { applyFontScale, loadFontScale } from './lib/preferences'

// 首屏渲染前应用已保存的字号，避免出现先默认后跳变的闪烁
applyFontScale(loadFontScale())

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
