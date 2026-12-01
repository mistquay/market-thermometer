import { createPortal } from 'react-dom'
import { Download, Printer } from 'lucide-react'

export type ReportSection = {
  title: string
  paragraphs?: string[]
  bullets?: string[]
  table?: { columns: string[]; rows: string[][] }
}

export type ResearchDocument = { title: string; filename: string; meta: string[]; sections: ReportSection[] }

const markdownText = (value: string) => value.replace(/([\\`*_{}\[\]<>#~|])/g, '\\$1')
const markdownCell = (cell: string) => markdownText(cell.replace(/\s*\r?\n\s*/g, ' '))

function markdown(report: ResearchDocument) {
  const lines = [`# ${markdownText(report.title)}`, '', ...report.meta.flatMap(line => [markdownText(line), ''])]
  for (const section of report.sections) {
    lines.push(`## ${markdownText(section.title)}`, '')
    if (section.paragraphs?.length) lines.push(...section.paragraphs.flatMap(line => [markdownText(line), '']))
    if (section.bullets?.length) lines.push(...section.bullets.map(line => `- ${markdownCell(line)}`), '')
    if (section.table) {
      const row = (cells: string[]) => `| ${cells.map(markdownCell).join(' | ')} |`
      lines.push(row(section.table.columns), row(section.table.columns.map(() => '---')), ...section.table.rows.map(row), '')
    }
  }
  return lines.join('\n')
}

function downloadMarkdown(report: ResearchDocument) {
  const url = URL.createObjectURL(new Blob([markdown(report)], { type: 'text/markdown;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = `${report.filename}.md`
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 500)
}

export default function ResearchReportActions({ report }: { report: ResearchDocument }) {
  return <>
    <div className="actions" aria-label={`${report.title}导出`}>
      <button type="button" className="btn" onClick={() => downloadMarkdown(report)}><Download size={14} aria-hidden /> 导出 Markdown</button>
      <button type="button" className="btn" onClick={() => window.print()}><Printer size={14} aria-hidden /> 打印 / PDF</button>
    </div>
    {createPortal(<article className="research-print-sheet" aria-label={report.title}>
      <header><h1>{report.title}</h1>{report.meta.map((line, index) => <p key={index}>{line}</p>)}</header>
      {report.sections.map((section, index) => <section key={index}>
        <h2>{section.title}</h2>
        {section.paragraphs?.map((line, i) => <p key={i}>{line}</p>)}
        {!!section.bullets?.length && <ul>{section.bullets.map((line, i) => <li key={i}>{line}</li>)}</ul>}
        {section.table && <table>
          <thead><tr>{section.table.columns.map((column, i) => <th key={i} scope="col">{column}</th>)}</tr></thead>
          <tbody>{section.table.rows.map((row, i) => <tr key={i}>{row.map((cell, j) => <td key={j}>{cell}</td>)}</tr>)}</tbody>
        </table>}
      </section>)}
    </article>, document.body)}
  </>
}
