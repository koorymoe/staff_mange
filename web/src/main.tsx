import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
// الخط جزء من البرنامج نفسه (مو من سيرفر برّا) — يشتغل حتى بشبكة الشركة المقفولة.
// تجوال، نفس خط النظام القديم وملفاته (دازاي 12-07: «الالوان والترتيبات من القديم»).
import './assets/fonts/fonts.css'
import './index.css'
import App from './App'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/$/, '') || undefined}>
      <App />
    </BrowserRouter>
  </StrictMode>,
)
