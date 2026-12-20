import {
  CodeXml,
  ChartColumnIncreasing,
  Monitor,
  Layers,
  FlaskConical,
  BriefcaseBusiness,
  PenTool,
} from '@lucide/vue'
import type { Fields } from '../api/jobs'
export function iconFor(title: string) {
  if (/前端|网页/.test(title)) return Monitor
  if (/数据|分析/.test(title)) return ChartColumnIncreasing
  if (/测试|质量/.test(title)) return FlaskConical
  if (/后端|开发|工程师/.test(title)) return CodeXml
  if (/设计/.test(title)) return PenTool
  if (/运营|产品/.test(title)) return Layers
  return BriefcaseBusiness
}
const skills = [
  'Go',
  'MySQL',
  '微服务',
  'Python',
  'SQL',
  '数据可视化',
  'Vue 3',
  'Vue',
  'TypeScript',
  'JavaScript',
  'React',
  'Java',
  'C++',
  'C#',
  'Redis',
  'Docker',
  'Kubernetes',
  'Figma',
  'Excel',
  'Git',
  'HTTP',
  'Linux',
  'Spring Boot',
  'Node.js',
  'Rust',
  'UI',
  'CSS',
  'HTML',
  '用户研究',
  '数据分析',
  '自动化测试',
  '接口测试',
  '小程序',
  '数据库',
  '事务',
]
export function tagsFor(job: Fields) {
  const input = (job.requirements + ' ' + job.description + ' ' + job.title).toLowerCase()
  const tokens: string[] = input.match(/[a-z][a-z0-9.+#]*/g) || []
  return skills
    .filter((skill) => {
      if (skill === 'Vue' && /vue\s*3/.test(input)) return false
      if (skill === 'Vue 3') return /vue\s*3/.test(input)
      if (skill === 'Go' && tokens.includes('golang')) return true
      return /^[a-z]/i.test(skill) && !skill.includes(' ')
        ? tokens.includes(skill.toLowerCase())
        : input.includes(skill.toLowerCase())
    })
    .map((skill) => (skill === 'Vue 3' && !input.includes('vue 3') ? 'Vue3' : skill))
    .slice(0, 3)
}
