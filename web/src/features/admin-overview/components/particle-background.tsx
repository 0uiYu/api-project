import { useEffect, useRef } from 'react'

import { useTheme } from '@/context/theme-provider'

interface Particle {
  x: number
  y: number
  vx: number
  vy: number
  r: number
  tone: string
}

export function ParticleBackground() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const { resolvedTheme } = useTheme()

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    if (resolvedTheme !== 'dark') return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const reduced =
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    let width = 0
    let height = 0
    let particles: Particle[] = []
    let frame = 0
    const mouse = { x: -9999, y: -9999 }

    const resize = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 2)
      width = canvas.clientWidth || window.innerWidth
      height = canvas.clientHeight || window.innerHeight
      canvas.width = Math.round(width * dpr)
      canvas.height = Math.round(height * dpr)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    }

    const seed = () => {
      const count = Math.min(
        64,
        Math.max(28, Math.round((width * height) / 30000))
      )
      particles = Array.from({ length: count }, () => ({
        x: Math.random() * width,
        y: Math.random() * height,
        vx: (Math.random() - 0.5) * 0.16,
        vy: (Math.random() - 0.5) * 0.16,
        r: Math.random() * 1.3 + 0.5,
        tone: Math.random() < 0.5 ? '125,211,252' : '129,140,248',
      }))
    }

    const step = () => {
      ctx.clearRect(0, 0, width, height)
      if (!reduced) {
        for (const particle of particles) {
          particle.x += particle.vx
          particle.y += particle.vy
          if (particle.x < -24) particle.x = width + 24
          if (particle.x > width + 24) particle.x = -24
          if (particle.y < -24) particle.y = height + 24
          if (particle.y > height + 24) particle.y = -24
        }
      }
      const linkDistance = 125
      for (let i = 0; i < particles.length; i++) {
        const a = particles[i]
        for (let j = i + 1; j < particles.length; j++) {
          const b = particles[j]
          const dx = a.x - b.x
          const dy = a.y - b.y
          const distance = Math.sqrt(dx * dx + dy * dy)
          if (distance < linkDistance) {
            ctx.beginPath()
            ctx.moveTo(a.x, a.y)
            ctx.lineTo(b.x, b.y)
            ctx.strokeStyle = `rgba(125,211,252,${(1 - distance / linkDistance) * 0.16})`
            ctx.lineWidth = 0.7
            ctx.stroke()
          }
        }
        const mouseDx = a.x - mouse.x
        const mouseDy = a.y - mouse.y
        const mouseDistance = Math.sqrt(
          mouseDx * mouseDx + mouseDy * mouseDy
        )
        if (mouseDistance < 160) {
          ctx.beginPath()
          ctx.moveTo(a.x, a.y)
          ctx.lineTo(mouse.x, mouse.y)
          ctx.strokeStyle = `rgba(125,211,252,${(1 - mouseDistance / 160) * 0.24})`
          ctx.lineWidth = 0.8
          ctx.stroke()
        }
        ctx.beginPath()
        ctx.arc(a.x, a.y, a.r, 0, Math.PI * 2)
        ctx.fillStyle = `rgba(${a.tone},0.62)`
        ctx.shadowColor = `rgba(${a.tone},0.9)`
        ctx.shadowBlur = 7
        ctx.fill()
        ctx.shadowBlur = 0
      }
      if (!reduced) frame = requestAnimationFrame(step)
    }

    const handlePointerMove = (event: PointerEvent) => {
      mouse.x = event.clientX
      mouse.y = event.clientY
    }
    const handlePointerLeave = () => {
      mouse.x = -9999
      mouse.y = -9999
    }
    const handleResize = () => {
      resize()
      seed()
      if (reduced) step()
    }

    resize()
    seed()
    step()
    window.addEventListener('resize', handleResize)
    window.addEventListener('pointermove', handlePointerMove)
    window.addEventListener('pointerleave', handlePointerLeave)

    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('resize', handleResize)
      window.removeEventListener('pointermove', handlePointerMove)
      window.removeEventListener('pointerleave', handlePointerLeave)
    }
  }, [resolvedTheme])

  return <canvas ref={canvasRef} className='ao-bg-canvas' aria-hidden='true' />
}
