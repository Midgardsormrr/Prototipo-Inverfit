export function calcAsym(izq: number | null, der: number | null): number | null {
  if (izq == null || der == null || izq <= 0 || der <= 0) return null
  const avg = (izq + der) / 2
  if (avg <= 0) return null
  return Number((Math.abs(izq - der) / avg * 100).toFixed(1))
}

export function calcRel(val: number | null, peso: number | null): number | null {
  if (val == null || val <= 0 || !peso || peso <= 0) return null
  return Number((val / peso).toFixed(1))
}
