import { jsPDF } from 'jspdf'
import { toCanvas } from 'html-to-image'

// Snapshot every sheet before rendering so edits during export cannot mix student records.
function snapshot(source: HTMLElement) {
  const copy = source.cloneNode(true) as HTMLElement
  const fields = copy.querySelectorAll('input, select, textarea')
  source.querySelectorAll('input, select, textarea').forEach((field, i) => {
    const value = document.createElement('span')
    value.className = field.className
    Object.assign(value.style, { display: 'inline-block', height: 'auto', whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' })
    value.textContent = field instanceof HTMLSelectElement
      ? field.selectedOptions[0]?.textContent || '—'
      : (field as HTMLInputElement).value || '—'
    fields[i]!.replaceWith(value)
  })
  for (const sheet of copy.children) (sheet as HTMLElement).style.display = 'block'
  Object.assign(copy.style, { position: 'fixed', left: '-12000px', top: '0', width: '1120px', padding: '0', color: '#191A1D' })
  copy.inert = true
  return copy
}

export async function exportWorkbook(source: HTMLElement, titles: string[], student: string) {
  const copy = snapshot(source)
  if (copy.children.length !== titles.length) throw new Error('Ficha incompleta')
  document.body.append(copy)
  try {
    await document.fonts.ready
    const pdf = new jsPDF({ unit: 'mm', format: 'a4' })
    for (const [index, title] of titles.entries()) {
      const sheet = copy.children[index] as HTMLElement
      const canvas = await toCanvas(sheet, { pixelRatio: 2, backgroundColor: '#FAF9F6', skipFonts: true })
      if (!canvas.height || !canvas.width) throw new Error('Hoja vacía')
      if (index) pdf.addPage()
      pdf.setTextColor('#191A1D').setFontSize(11).text(title, 10, 12)
      pdf.setFontSize(9).text(student, 10, 19, { maxWidth: 185 })
      const scale = Math.min(190 / canvas.width, 255 / canvas.height)
      pdf.addImage(canvas.toDataURL('image/jpeg', 0.95), 'JPEG', 10, 26, canvas.width * scale, canvas.height * scale)
      pdf.text('INVERFIT   |   Confidencial', 10, 289)
      pdf.text(`${index + 1} / ${titles.length}`, 200, 289, { align: 'right' })
      canvas.width = 0
    }
    pdf.save(`INVERFIT-Ficha-${student.replace(/[^\p{L}\d]+/gu, '-')}.pdf`)
  } finally {
    copy.remove()
  }
}
