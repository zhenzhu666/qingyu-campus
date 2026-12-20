import { request } from './client'
export type Status = 'OPEN' | 'CLOSED' | 'DRAFT'
export interface Fields {
  title: string
  city: string
  description: string
  requirements: string
}
export interface Job extends Fields {
  id: string
  status: Status
  createdAt: string
  updatedAt: string
  applied: boolean
  applicationCount: number
}
export interface JobList {
  items: Job[]
  cities: string[]
  stats: { total: number; open: number; received: number; pending: number }
  total: number
  page: number
  pageSize: number
}
export const listJobs = (page = 1, hr = false, filters: Record<string, string> = {}) => {
  const qs = new URLSearchParams({ page: String(page), pageSize: hr ? '5' : '10' })
  for (const [key, value] of Object.entries(filters)) if (value) qs.set(key, value)
  return request<JobList>((hr ? '/hr' : '') + '/jobs?' + qs)
}
