import { request } from './client'
import type { Fields } from './jobs'
import type { ResumeFields } from './resume'

export interface Summary {
  id: string
  jobId: string
  title: string
  city: string
  name: string
  school: string
  major: string
  filename: string
  status: 'SUBMITTED' | 'VIEWED'
  createdAt: string
}
export interface RecordsPage {
  items: Summary[]
  page: number
  pageSize: number
  total: number
  jobTitle: string
  viewed: number
}
export interface Snapshot {
  id: string
  job: Fields & { id: string }
  resume: { filename: string; fields: ResumeFields }
  status: Summary['status']
  createdAt: string
}
export const timeLabel = (value: string) =>
  new Date(value).toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
export const apply = (id: string, revision: number) =>
  request<{ id: string }>('/jobs/' + id + '/applications', 'POST', { revision })
export const applicationsPath = (jobId?: string) =>
  jobId === undefined
    ? '/me/applications'
    : '/hr/jobs/' + encodeURIComponent(jobId) + '/applications'
export async function downloadApplication(jobId: string, id: string, filename: string) {
  const blob = await request<Blob>(
    applicationsPath(jobId) + '/' + id + '/file',
    'GET',
    undefined,
    true,
  )
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 10000)
}
