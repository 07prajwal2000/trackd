import '@mantine/core/styles.css'
import './styles.css'
import { MantineProvider } from '@mantine/core'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'

createRoot(document.getElementById('root')!).render(
  <StrictMode><MantineProvider defaultColorScheme="light" theme={{ primaryColor: 'indigo', fontFamily: 'Inter, ui-sans-serif, system-ui, sans-serif' }}><App /></MantineProvider></StrictMode>,
)
