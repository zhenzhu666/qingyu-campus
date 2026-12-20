<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { ElButton, ElSkeleton } from 'element-plus'
import { UploadCloud, FileText, Download, CheckCircle2, Info, FileCheck2 } from '@lucide/vue'
import { ApiError } from '../api/client'
import {
  getResume,
  saveDraft,
  confirmResume,
  uploadResume,
  original,
  type Resume,
  type ResumeFields,
} from '../api/resume'

import { useAuth } from '../stores/auth'
import { completion } from '../api/resume'
const auth = useAuth()
const inputs = [
  ['name', '姓名', 80, 0],
  ['phone', '手机', 32, 0],
  ['email', '邮箱', 254, 0],
  ['school', '学校', 160, 0],
  ['major', '专业', 160, 0],
  ['education', '教育经历', 4000, 2],
  ['skills', '专业技能', 4000, 2],
  ['projects', '项目经历', 8000, 5],
] as const
const versions = ['draft', 'confirmed'] as const
const titles = { draft: '草稿', confirmed: '正式版' }
const resume = ref<Resume>(),
  fields = ref<ResumeFields>(),
  picker = ref<HTMLInputElement>()
const busy = ref(''),
  error = ref(''),
  message = ref(''),
  conflict = ref(false),
  drag = ref(false)
const current = computed(() => resume.value?.draft ?? resume.value?.confirmed)
const dirty = computed(
  () =>
    !!fields.value && inputs.some(([key]) => fields.value?.[key] !== current.value?.fields[key]),
)
const missing = computed(() =>
  inputs
    .filter(([key]) => !fields.value?.[key].trim())
    .map(([, label]) => label)
    .join('、'),
)
function useVersion(next: Resume) {
  resume.value = next
  if (auth.user?.role === 'STUDENT')
    auth.profileName = next.confirmed?.fields.name || next.draft?.fields.name || ''
  fields.value = current.value ? { ...current.value.fields } : undefined
  conflict.value = false
}
async function run(state: string, fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = state
  message.value = error.value = ''
  try {
    await fn()
  } catch (e) {
    error.value = (e as Error).message
    if (e instanceof ApiError && e.status === 409) conflict.value = true
  } finally {
    busy.value = ''
  }
}
function discard() {
  return !dirty.value || window.confirm('有未保存的修改，确定要放弃吗？')
}
onBeforeRouteLeave((to) => to.path === '/login' || discard())
function load() {
  if (discard()) void run('正在加载', async () => useVersion(await getResume()))
}
onMounted(load)
function select(files: FileList | null) {
  drag.value = false
  if (!files?.length || !resume.value || busy.value || conflict.value) return
  const file = files[0],
    count = files.length
  if (picker.value) picker.value.value = ''
  void run('正在上传并解析', async () => {
    if (count > 1) throw new Error('每次只能选择一个文件')
    if (!/\.(pdf|docx)$/i.test(file.name)) throw new Error('请选择 PDF 或 DOCX 文件')
    if (!file.size || file.size > 10 * 1024 * 1024)
      throw new Error('文件不能为空，且不能超过 10 MB')
    if (!discard()) return
    useVersion(await uploadResume(resume.value!.revision, file))
    message.value = '已生成草稿，请核对以下内容'
  })
}
function persist(confirm = false) {
  void run(confirm ? '正在确认' : '正在保存', async () => {
    if (!resume.value || !fields.value) return
    if (dirty.value) useVersion(await saveDraft(resume.value.revision, fields.value))
    if (confirm) useVersion(await confirmResume(resume.value.revision))
    message.value = confirm ? '已确认为正式版' : '草稿已保存'
  })
}
function download(version: (typeof versions)[number]) {
  void run('正在下载', async () => {
    const state = resume.value!
    const blob = await original(state.revision, version)
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = state[version]!.filename
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 10000)
  })
}
</script>

<template>
  <main class="wrap resume-page">
    <div class="page-heading">
      <div>
        <h1>我的简历</h1>
        <p>
          {{
            resume?.confirmed
              ? '已确认的正式版可用于投递。新草稿确认后才会替换正式版。'
              : '上传简历，核对自动填写的内容，确认后即可用于投递。'
          }}
        </p>
      </div>
      <span v-if="resume?.confirmed" class="ready"><CheckCircle2 :size="16" />已有正式版</span>
    </div>
    <ElSkeleton v-if="!resume && busy" :rows="5" animated />
    <div v-if="error" class="notice problem" role="alert">
      <Info :size="18" /><span>{{ error }}</span>
      <button v-if="conflict || !resume" type="button" @click="load">重新加载</button>
    </div>
    <div v-if="resume" :class="{ workspace: current }">
      <aside class="panel source" :class="{ first: !current }">
        <h2 v-if="current">简历原件</h2>
        <template v-for="version in versions" :key="version">
          <section v-if="resume[version]" class="file-row">
            <FileText :size="23" />
            <div>
              <strong>{{ titles[version] }}</strong>
              <p class="filename">{{ resume[version]!.filename }}</p>
              <small
                >更新于
                {{
                  new Date(resume[version]!.updatedAt).toLocaleString('zh-CN', {
                    dateStyle: 'short',
                    timeStyle: 'short',
                  })
                }}</small
              >
            </div>
            <button
              type="button"
              :aria-label="'下载' + titles[version] + '原件'"
              :title="'下载' + titles[version] + '原件'"
              :disabled="!!busy"
              @click="download(version)"
            >
              <Download :size="18" />
            </button>
          </section>
        </template>
        <details v-if="resume.confirmed && (resume.draft || dirty)">
          <summary>对照已确认的内容</summary>
          <dl>
            <template v-for="[key, label] in inputs" :key="key">
              <dt>{{ label }}</dt>
              <dd>{{ resume.confirmed.fields[key] || '未填写' }}</dd>
            </template>
          </dl>
        </details>
        <input
          ref="picker"
          hidden
          type="file"
          accept=".pdf,.docx"
          aria-label="选择简历文件"
          @change="select(picker?.files ?? null)"
        />
        <button
          class="drop"
          :class="{ drag }"
          :disabled="!!busy || conflict"
          @click="picker?.click()"
          @dragover.prevent="drag = true"
          @dragleave="drag = false"
          @drop.prevent="select($event.dataTransfer?.files ?? null)"
        >
          <span class="art"><UploadCloud :size="current ? 27 : 39" :stroke-width="1.65" /></span>
          <strong>{{
            busy === '正在上传并解析'
              ? busy + '…'
              : current
                ? '重新上传'
                : '将简历拖到这里，或点击选择文件'
          }}</strong>
          <span>PDF 或 DOCX，单个文件不超过 10 MB</span>
          <span v-if="!current" class="choose">选择简历</span>
        </button>
        <p class="hint" v-if="current">重新上传会替换当前草稿。修改表单不会改写上传的原件。</p>
        <p class="hint" v-else>
          <FileCheck2 :size="17" />优先使用可以选中文字的简历。扫描件需要手动填写。
        </p>
      </aside>
      <form class="panel form editor" v-if="fields && current" @submit.prevent="persist(true)">
        <div class="form-head">
          <h2>简历信息 · {{ completion(fields) }}%</h2>
          <span class="badge" :class="{ DRAFT: dirty || resume.draft }">{{
            dirty ? '尚未保存' : resume.draft ? '待确认草稿' : '正式版'
          }}</span>
        </div>
        <p class="guidance">请填写姓名，并至少提供手机或邮箱中的一项。</p>
        <div class="reminder" v-if="current.warnings.length || missing">
          <p v-for="(note, i) in current.warnings" :key="i">{{ note }}</p>
          <p v-if="missing">尚未填写　{{ missing }}</p>
        </div>
        <fieldset :disabled="!!busy">
          <template v-for="[key, label, limit, rows] in inputs" :key="key">
            <h3 v-if="key === 'name' || key === 'school' || key === 'skills'" class="wide">
              {{ key === 'name' ? '基本信息' : key === 'school' ? '教育背景' : '技能与项目' }}
            </h3>
            <label :class="{ wide: rows || key === 'name' }">
              {{ label }}
              <input
                v-if="!rows"
                v-model="fields[key]"
                :maxlength="limit"
                :inputmode="key === 'phone' ? 'tel' : key === 'email' ? 'email' : 'text'"
              />
              <textarea v-else v-model="fields[key]" :rows="rows" :maxlength="limit"></textarea>
            </label>
          </template>
        </fieldset>
        <footer>
          <span role="status">{{ busy || message }}</span>
          <div>
            <ElButton :disabled="!!busy || conflict || !dirty" @click="persist()"
              >保存草稿</ElButton
            >
            <ElButton
              type="primary"
              native-type="submit"
              :disabled="!!busy || conflict || (!dirty && !resume.draft)"
              >确认简历</ElButton
            >
          </div>
        </footer>
      </form>
    </div>
  </main>
</template>

<style scoped src="./resume.css"></style>
