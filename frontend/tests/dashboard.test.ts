import { test, expect } from 'vitest'
import { completion } from '../src/api/resume'
import { tagsFor } from '../src/views/jobDisplay'

test('七项简历完整度，手机和邮箱是同一项', () => {
  const fields = {
    name: '甲',
    phone: '',
    email: 'a@example.org',
    school: '大学',
    major: '软件',
    education: '本科',
    skills: 'Go',
    projects: '   ',
  }
  expect(completion()).toBe(0)
  expect(completion(fields)).toBe(86)
  expect(completion({ ...fields, phone: '00000000001' })).toBe(86)
  expect(completion({ ...fields, projects: '预约' })).toBe(100)
})
test('岗位技能不把 MySQL 当 SQL 或 JavaScript 当 Java', () => {
  const job = { title: '开发', city: '武汉', requirements: 'Go、MySQL 和微服务', description: '' }
  expect(tagsFor(job)).toEqual(['Go', 'MySQL', '微服务'])
  expect(tagsFor({ ...job, requirements: 'Vue3 + JavaScript' })).toEqual(['Vue3', 'JavaScript'])
  expect(tagsFor({ ...job, requirements: '熟悉 Python 和 SQL' })).toEqual(['Python', 'SQL'])
})
