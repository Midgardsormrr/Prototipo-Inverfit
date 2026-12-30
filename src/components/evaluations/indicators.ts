import { calcAsym, calcRel } from './strength'
import type { Evaluation } from '@/types'

type Indicator = {
  category: string
  label: string
  unit: string
  read: (ev: Evaluation) => number | undefined
}

export const indicators: Indicator[] = []
function group(category: string, section: keyof Evaluation, fields: Record<string, [string, string]>) {
  for (const [key, [label, unit]] of Object.entries(fields)) {
    indicators.push({category, label, unit, read(ev) {
      if (key === 'seniorTug' && ev.protocol !== 'adulto_mayor') return
      const raw = (ev[section] as Record<string, unknown> | undefined)?.[key]
      if (typeof raw === 'number' && Number.isFinite(raw)) return raw
      if (typeof raw === 'string' && section === 'romPatterns') {
        const match = raw.trim().match(/^([+-]?\d+(?:[.,]\d+)?)\s*(cm|°|º)?$/i)
        if (match && (!match[2] || (unit === 'cm') === (match[2].toLowerCase() === 'cm'))) return Number(match[1].replace(',', '.'))
      }
    }})
  }
}
group('Composición corporal','anthropometry',{
  weightKg:['Peso','kg'], fatPercentage:['Grasa corporal','%'], muscleMassKg:['Masa muscular','kg'],
  imc:['IMC','kg/m²'], heightCm:['Estatura','cm']
})
group('Signos vitales','vitalSigns',{
  spo2:['Saturación de oxígeno','%'], systolicBP:['Presión sistólica','mmHg'],
  diastolicBP:['Presión diastólica','mmHg'], restingHR:['Frecuencia en reposo','lpm']
})
group('Movilidad','romPatterns',{
  kneeToWallLeft:['Rodilla a pared · izq.','cm'], kneeToWallRight:['Rodilla a pared · der.','cm'],
  aslrLeft:['ASLR · izq.','°'],aslrRight:['ASLR · der.','°']
})
group('Fuerza','dynamometry',{
  rightHandKg:['Prensión · der.','kg'],leftHandKg:['Prensión · izq.','kg'],asymmetryPercent:['Asimetría de prensión','%']
})
for (const [key, name] of Object.entries({imtp:'IMTP',legExtension:'Extensión',legCurl:'Flexión',hipAbduction:'Abducción'})) {
  group('Fuerza','isometricStrength',{[key+'LeftN']:[name+' · izq.','N'],[key+'RightN']:[name+' · der.','N']})
  const side = (ev: Evaluation, suffix: string) => {
    const values = ev.isometricStrength
    const value = values?.[(key + suffix) as keyof NonNullable<Evaluation['isometricStrength']>]
    return typeof value === 'number' ? value : null
  }
  indicators.push(
    {category:'Fuerza', label:name+' · asimetría', unit:'%', read:ev => calcAsym(side(ev,'LeftN'),side(ev,'RightN')) ?? undefined},
    {category:'Fuerza', label:name+' · fuerza relativa', unit:'N/kg', read:ev =>
      calcRel(Math.max(side(ev,'LeftN') ?? 0, side(ev,'RightN') ?? 0), ev.anthropometry?.weightKg ?? null) ?? undefined}
  )
}
group('Potencia','boscoJump',{
  squatJumpCm:['Squat Jump','cm'], cmjCm:['CMJ','cm'], abalakovCm:['Abalakov','cm'], dropJumpCm:['Drop Jump','cm'],
  squatJumpFlightMs:['Vuelo SJ','ms'],cmjFlightMs:['Vuelo CMJ','ms'],abalakovFlightMs:['Vuelo Abalakov','ms'],dropJumpContactMs:['Contacto DJ','ms']
})
group('Rendimiento','velocityEncoder',{loadKg:['Sentadilla · carga','kg'], velocityMs:['Sentadilla · velocidad','m/s'],estimated1RM:['Sentadilla · 1RM estimado','kg']})
for (const [key,name] of Object.entries({adrBench:'Press banca',adrDeadlift:'Peso muerto',adrPullup:'Dominada'})) {
  group('Rendimiento','workbookData',{[key+'Load']:[name+' · carga','kg'],[key+'Vmp']:[name+' · velocidad','m/s'],[key+'RM']:[name+' · 1RM estimado','kg']})
}
group('Adulto mayor','seniorFitness',{
  sitToStand5s:['Levantarse 5 veces','s'],chairStandReps:['Levantarse de la silla','rep.'],
  armCurlReps:['Flexión de brazo','rep.'],walk6MinMeters:['Caminata de 6 min','m']
})
group('Adulto mayor','workbookData',{seniorTug:['Timed Up and Go','s']})
