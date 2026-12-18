import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { MotionConfig, LazyMotion, domAnimation } from 'motion/react'
import { Toaster } from '@/components/ui/toast'
import { client } from '@/lib/api'
import { router } from '@/app/router'
import './styles/global.css'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      <MotionConfig reducedMotion="user"><LazyMotion features={domAnimation} strict>
        <Toaster><RouterProvider router={router}/></Toaster>
      </LazyMotion></MotionConfig>
    </QueryClientProvider>
  </StrictMode>,
)
