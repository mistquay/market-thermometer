import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { startBootstrap } from './api/bootstrap'
import App from './App'
import { ThemeProvider } from './theme'
import { FeedbackProvider } from './ui/Feedback'
import './styles.css'

// v4 P1：在挂载 React 之前接管（或发出）外壳首屏的 /api/bootstrap。index.html 的 boot 脚本通常已在入口分块下载前发出，
// 这里把结果交给请求层预置；外壳组件的首批请求直接取用，不再逐个往返。
void startBootstrap()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider>
      <FeedbackProvider>
        <App />
      </FeedbackProvider>
    </ThemeProvider>
  </StrictMode>,
)
