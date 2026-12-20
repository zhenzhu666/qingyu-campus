import { request } from './client'

export interface ResumeFields {
  name: string
  phone: string
  email: string
  school: string
  major: string
  education: string
  skills: string
  projects: string
}
interface Version {
  filename: string
  fields: ResumeFields
  updatedAt: string
  warnings: string[]
}
export interface Resume {
  revision: number
  draft: Version | null
  confirmed: Version | null
}

const path = '/me/resume'
export const getResume = () => request<Resume>(path)
export const saveDraft = (revision: number, fields: ResumeFields) =>
  request<Resume>(path + '/draft', 'PUT', { revision, fields })
export const confirmResume = (revision: number) =>
  request<Resume>(path + '/confirm', 'POST', { revision })
export function uploadResume(revision: number, file: File) {
  const data = new FormData()
  data.append('revision', String(revision))
  data.append('file', file)
  return request<Resume>(path + '/upload', 'POST', data)
}
export function original(revision: number, version: 'draft' | 'confirmed') {
  return request<Blob>(
    path + '/file?revision=' + revision + '&version=' + version,
    'GET',
    undefined,
    true,
  )
}

// Phone and email are alternatives for the same contact requirement.
export function completion(f?: ResumeFields) {
  if (!f) return 0
  return Math.round(
    (100 *
      [
        f.name,
        f.phone.trim() || f.email,
        f.school,
        f.major,
        f.education,
        f.skills,
        f.projects,
      ].filter((s) => s.trim()).length) /
      7,
  )
}
