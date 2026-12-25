export interface ChartPoint {
  x: number
  y: number
}

export interface ChartScale {
  step: number
  max: number
  ticks: number[]
}

export function buildChartScale(maxValue: number, targetTicks = 4): ChartScale {
  if (!Number.isFinite(maxValue) || maxValue <= 0) {
    return { step: 1, max: 4, ticks: [0, 1, 2, 3, 4] }
  }
  const raw = maxValue / targetTicks
  const power = Math.pow(10, Math.floor(Math.log10(raw)))
  const candidates = [1, 2, 2.5, 5, 10].map((multiplier) => multiplier * power)
  let step = candidates.at(-1) ?? 1
  for (const candidate of candidates) {
    if (Math.ceil(maxValue / candidate) <= 6) {
      step = candidate
      break
    }
  }
  const count = Math.max(1, Math.ceil(maxValue / step))
  const ticks: number[] = []
  for (let i = 0; i <= count; i++) ticks.push(step * i)
  return { step, max: step * count, ticks }
}

export function smoothLinePath(points: ChartPoint[]): string {
  if (points.length === 0) return ''
  let path = `M ${points[0].x} ${points[0].y}`
  for (let i = 0; i < points.length - 1; i++) {
    const current = points[i]
    const next = points[i + 1]
    const middleX = (current.x + next.x) / 2
    path += ` C ${middleX} ${current.y}, ${middleX} ${next.y}, ${next.x} ${next.y}`
  }
  return path
}

export function smoothAreaPath(points: ChartPoint[], baselineY: number): string {
  if (points.length === 0) return ''
  const line = smoothLinePath(points)
  const last = points.at(-1)
  const first = points[0]
  if (!last || !first) return ''
  const reversed = [...points].reverse()
  const reversedLine = smoothLinePath(reversed)
  const reverseSegment = ` L${reversedLine.slice(1)}`
  return `${line} L ${last.x} ${baselineY} L ${first.x} ${baselineY}${reverseSegment} Z`
}
