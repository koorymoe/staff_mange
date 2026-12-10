import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import '../assets/fonts/fonts.css'
import '../index.css'
import PowerApp from './PowerApp'

// نظام المولدات والكهرباء — مدخل مستقل (web/power/index.html). ما يحمّل ولا صفحة من نظام الشركة.
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <PowerApp />
    </BrowserRouter>
  </StrictMode>,
)
