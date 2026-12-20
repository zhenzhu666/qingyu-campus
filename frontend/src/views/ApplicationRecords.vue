<script setup lang="ts">
import { ref, onMounted } from 'vue'
import AnalysisPanel from './AnalysisPanel.vue'
import { ElDrawer, ElPagination, ElSkeleton } from 'element-plus'
import {
  ArrowLeft,
  RefreshCw,
  Inbox,
  ChevronRight,
  BriefcaseBusiness,
  Search,
  FileText,
  Download,
  Check,
  Clock3,
} from '@lucide/vue'
import { request } from '../api/client'
import {
  applicationsPath,
  downloadApplication,
  timeLabel,
  type Summary,
  type RecordsPage,
  type Snapshot,
} from '../api/applications'

const props = defineProps<{ jobId?: string; hr?: boolean }>()
defineSlots<{
  heading(props: { title: string }): unknown
  summary(props: { row: Summary }): unknown
  empty(): unknown
}>()
const path = props.hr && !props.jobId ? '/hr/applications' : applicationsPath(props.jobId)
const search = ref(''),
  status = ref('')
const detailPath = (row: Summary) =>
  applicationsPath(props.hr ? row.jobId : undefined) + '/' + row.id
let revision = 0
const page = ref<RecordsPage>(),
  loading = ref(true),
  error = ref(''),
  selected = ref<Summary>(),
  detail = ref<Snapshot>()
const visible = ref(false),
  issue = ref(''),
  downloading = ref(false),
  downloadError = ref('')
const sections = [
  ['education', '教育经历'],
  ['skills', '专业技能'],
  ['projects', '项目经历'],
] as const
const labels = { SUBMITTED: '待查看', VIEWED: '已查看' }
async function load(index = 1) {
  const current = ++revision
  loading.value = true
  error.value = ''
  try {
    const qs = new URLSearchParams({ page: String(index) })
    if (search.value.trim()) qs.set('q', search.value.trim())
    if (status.value) qs.set('status', status.value)
    const result = await request<RecordsPage>(path + '?' + qs)
    if (current === revision) page.value = result
  } catch (e) {
    if (current === revision) error.value = (e as Error).message
  } finally {
    if (current === revision) loading.value = false
  }
}
async function open(row: Summary) {
  selected.value = row
  visible.value = true
  detail.value = undefined
  downloadError.value = issue.value = ''
  try {
    const view = await request<Snapshot>(detailPath(row))
    row.status = view.status
    if (selected.value?.id === row.id) detail.value = view
  } catch (e) {
    if (selected.value?.id === row.id) issue.value = (e as Error).message
  }
}
async function download() {
  if (!props.hr || !detail.value || downloading.value) return
  const view = detail.value
  downloading.value = true
  downloadError.value = ''
  try {
    await downloadApplication(view.job.id, view.id, view.resume.filename)
  } catch (e) {
    if (detail.value?.id === view.id) downloadError.value = (e as Error).message
  } finally {
    downloading.value = false
  }
}
onMounted(() => load())
function refreshFiltered() {
  if (status.value === 'SUBMITTED' && detail.value?.status === 'VIEWED') {
    const index = page.value?.page ?? 1
    load(index > 1 && page.value?.items.length === 1 ? index - 1 : index)
  }
}
function reset() {
  search.value = ''
  status.value = ''
  load()
}
</script>
<template>
  <main class="wrap records">
    <RouterLink v-if="hr" class="back" to="/hr/jobs"
      ><ArrowLeft :size="17" />返回岗位管理</RouterLink
    >
    <header class="page-heading">
      <div><slot name="heading" :title="page?.jobTitle || ''" /></div>
      <button class="refresh" :disabled="loading" @click="load(page?.page)">
        <RefreshCw :size="16" />刷新
      </button>
    </header>
    <form v-if="hr" class="inbox-filters" @submit.prevent="load()">
      <label
        ><Search :size="19" /><input
          type="search"
          aria-label="搜索姓名"
          placeholder="搜索姓名"
          v-model="search"
          maxlength="80"
          @search="load()"
      /></label>
      <select aria-label="投递状态" v-model="status" @change="load()">
        <option value="">全部状态</option>
        <option value="SUBMITTED">待查看</option>
        <option value="VIEWED">已查看</option>
      </select>
      <button class="plain">搜索</button>
    </form>
    <ElSkeleton v-if="loading" animated :rows="5" />
    <section v-else-if="error" role="alert" class="empty">
      {{ error }} <button @click="load()">重试</button>
    </section>
    <section v-else-if="!page?.total" class="empty">
      <template v-if="status || search"
        >没有符合条件的投递 <button @click="reset">清空筛选</button></template
      >
      <template v-else><Inbox :size="36" color="#08775e" /><slot name="empty" /></template>
    </section>
    <template v-else>
      <div class="list-head">
        {{ hr ? '全部简历' : '全部投递' }}<span>{{ page.total }}</span>
      </div>
      <section class="records-list" :class="{ received: hr }">
        <div v-if="hr" class="columns" aria-hidden="true">
          <span>姓名</span><span>学校与专业</span><span>投递时间</span><span>投递岗位</span
          ><span>状态</span>
        </div>
        <button
          type="button"
          class="record"
          :class="{ chosen: visible && selected?.id === row.id }"
          v-for="row in page.items"
          :key="row.id"
          @click="open(row)"
        >
          <span class="avatar" v-if="hr" aria-hidden="true">{{ Array.from(row.name).at(-1) }}</span
          ><span class="job-icon" v-else><BriefcaseBusiness /></span>
          <span v-if="hr" class="record-text applicant"
            ><strong>{{ row.name }}</strong
            ><span class="compact">{{ [row.school, row.major].filter(Boolean).join(' · ') }}</span
            ><span v-if="!jobId" class="compact">{{ row.title }}</span></span
          >
          <span v-else class="record-text"><slot name="summary" :row="row" /></span>
          <span v-if="hr" class="institution"
            ><span>{{ row.school || '未填写' }}</span
            ><span>{{ row.major || '未填写' }}</span></span
          >
          <time :datetime="row.createdAt">{{ timeLabel(row.createdAt) }} 投递</time>
          <span v-if="hr" class="position">{{ row.title }}</span>
          <span class="state" :class="row.status"
            ><Check v-if="row.status === 'VIEWED'" :size="15" /><Clock3 v-else :size="14" />{{
              labels[row.status]
            }}</span
          >
          <ChevronRight :size="18" class="arrow" />
        </button>
      </section>
      <ElPagination
        v-if="page.total > page.pageSize"
        layout="prev,pager,next"
        :pager-count="5"
        :current-page="page.page"
        :page-size="page.pageSize"
        :total="page.total"
        @current-change="load"
      />
    </template>
    <ElDrawer
      v-model="visible"
      title="投递详情"
      @closed="refreshFiltered"
      size="min(860px,100vw)"
      destroy-on-close
    >
      <section v-if="issue" role="alert" class="empty">
        {{ issue }} <button v-if="selected" @click="open(selected)">重试</button>
      </section>
      <article v-else-if="detail" class="snapshot">
        <header class="person">
          <span class="avatar">{{ Array.from(detail.resume.fields.name).at(-1) }}</span>
          <div class="identity">
            <div class="title-row">
              <h2>{{ detail.resume.fields.name }}</h2>
              <span class="state" :class="detail.status">{{ labels[detail.status] }}</span>
            </div>
            <p>
              {{
                [detail.resume.fields.school, detail.resume.fields.major]
                  .filter(Boolean)
                  .join(' · ')
              }}
            </p>
          </div>
          <button
            v-if="hr"
            class="download"
            aria-label="下载投递原件"
            :disabled="downloading"
            @click="download"
          >
            <Download :size="18" />{{ downloading ? '下载中…' : '下载原件' }}
          </button>
        </header>
        <p v-if="downloadError" role="alert" class="warning">{{ downloadError }}</p>
        <AnalysisPanel
          v-if="hr && visible"
          :key="detail.id"
          :path="applicationsPath(detail.job.id) + '/' + detail.id + '/analysis'"
        />
        <section v-if="hr">
          <h3>项目经历</h3>
          <p>{{ detail.resume.fields.projects || '未填写' }}</p>
        </section>
        <div class="file-row">
          <FileText :size="18" /><span>{{ detail.resume.filename }}</span
          >投递于 {{ timeLabel(detail.createdAt) }}
        </div>
        <dl>
          <dt>手机</dt>
          <dd>{{ detail.resume.fields.phone || '未填写' }}</dd>
          <dt>邮箱</dt>
          <dd>{{ detail.resume.fields.email || '未填写' }}</dd>
          <dt>学校</dt>
          <dd>{{ detail.resume.fields.school || '未填写' }}</dd>
          <dt>专业</dt>
          <dd>{{ detail.resume.fields.major || '未填写' }}</dd>
        </dl>
        <section v-for="[key, label] in hr ? sections.slice(0, 2) : sections" :key="key">
          <h3>{{ label }}</h3>
          <p>{{ detail.resume.fields[key] || '未填写' }}</p>
        </section>
        <section class="saved-job">
          <small>投递时的岗位</small>
          <h2>{{ detail.job.title }} · {{ detail.job.city }}</h2>
          <h3>岗位职责</h3>
          <p>{{ detail.job.description }}</p>
          <h3>任职要求</h3>
          <p>{{ detail.job.requirements }}</p>
        </section>
      </article>
      <ElSkeleton v-else animated :rows="8" />
    </ElDrawer>
  </main>
</template>
<style scoped>
.records:not(:has(.inbox-filters)) {
  max-width: 1180px;
}
.page-heading div {
  min-width: 0;
}
.refresh,
.state,
.download,
.file-row {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}
.refresh,
.download {
  border: 0;
  background: transparent;
  color: #08775e;
  white-space: nowrap;
}
.refresh {
  padding: 7px 14px;
  border: 1px solid #cee1d8;
  background: white;
  border-radius: 10px;
}
.refresh:hover,
.record:hover {
  background: #f3fbf7;
}
.empty :deep(p) {
  margin: 7px 0 20px;
}
.records-list {
  border-radius: 17px;
  background: white;
  border: 1px solid #dbe8e1;
  overflow: hidden;
}
.record {
  width: 100%;
  padding: 23px 26px;
  background: white;
  color: inherit;
  border: 0;
  display: grid;
  align-items: center;
  grid-template-columns: auto minmax(0, 1fr) auto auto auto;
  gap: 20px;
  text-align: left;
}
.record + .record {
  border-top: 1px solid #e8eeea;
}
.record:focus-visible {
  outline-offset: -3px;
}
.record-text {
  display: flex;
  flex-direction: column;
  gap: 3px;
  overflow-wrap: anywhere;
}
.record-text :deep(strong) {
  font-size: 18px;
}
.record-text :deep(span),
time,
.snapshot header p {
  color: #60786d;
  font-size: 14px;
}
.state {
  font-size: 13px;
  white-space: nowrap;
  border-radius: 20px;
  padding: 4px 11px;
  color: #80581c;
  background: #fff4d9;
}
.state.VIEWED {
  color: #07654f;
  background: #e0f4e8;
}
.records :deep(.el-pagination) {
  margin: 22px 0;
  justify-content: center;
}
.records :deep(.el-drawer__header) {
  border-bottom: 1px solid #dbe8e1;
  margin: 0;
  padding: 20px 24px;
  color: #17352d;
  font-weight: 700;
}
.snapshot {
  overflow-wrap: anywhere;
  padding: 0 8px 24px;
}
.snapshot h2 {
  font-size: 22px;
}
.snapshot h3 {
  font-size: 16px;
  margin: 25px 0 6px;
}
.snapshot p {
  white-space: pre-wrap;
  color: #374f48;
}
.file-row {
  display: flex;
  flex-wrap: wrap;
  gap: 9px;
  padding: 12px 14px;
  border-radius: 10px;
  background: #eff8f3;
  color: #175646;
  margin: 19px 0;
  font-size: 14px;
}
.file-row span {
  flex: 1 1 130px;
}
.download {
  padding: 4px 0;
  font-weight: 600;
}
dl {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 8px 22px;
}
dt,
small {
  color: #60786d;
}
dd {
  margin: 0;
}
.saved-job {
  border-top: 1px solid #dbe8e1;
  margin-top: 28px;
  padding-top: 20px;
}
.saved-job h2 {
  font-size: 19px;
  margin-top: 3px;
}
@media (max-width: 760px) {
  .record {
    padding: 17px 13px;
    gap: 4px 10px;
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
  .record-text :deep(strong) {
    font-size: 16px;
  }
  .record-text :deep(span),
  time {
    font-size: 12px;
  }
  .record time {
    grid-column: 2;
    grid-row: 2;
  }
  .arrow {
    display: none;
  }
  .state {
    font-size: 12px;
    gap: 3px;
    padding: 4px 8px;
  }
  .snapshot {
    padding: 0 0 16px;
  }
}

.person,
.inbox-filters,
.inbox-filters label {
  display: flex;
  align-items: center;
  gap: 14px;
}
.inbox-filters {
  margin: 20px 0;
  flex-wrap: wrap;
}
.inbox-filters label,
.inbox-filters select {
  background: white;
  border: 1px solid #ceded8;
  border-radius: 9px;
  padding: 8px 13px;
  height: 44px;
}
.inbox-filters label {
  flex: 1;
  max-width: 330px;
  min-width: 150px;
}
.inbox-filters input {
  border: none;
  min-width: 0;
  width: 100%;
  background: none;
}
.inbox-filters select {
  font-size: 15px;
}
.record:nth-child(3n + 2) .avatar {
  background: #e4f1fd;
  color: #326da3;
}
.record:nth-child(3n) .avatar {
  background: #fff3d6;
  color: #79582a;
}
.record.chosen {
  background: #e3f6ed;
}
.records :deep(.el-drawer__title) {
  font-weight: 700;
  font-size: 23px;
  color: #121f1d;
}
.snapshot .person {
  flex-wrap: wrap;
}
.person .avatar {
  width: 58px;
  height: 58px;
  font-size: 27px;
}
.identity {
  flex: 1;
  min-width: min(100%, 180px);
}
.person .download {
  border: 1px solid var(--green);
  border-radius: 8px;
  background: white;
  padding: 9px 15px;
  color: var(--green);
}
.person .download:hover {
  background: #eaf6f0;
}
.person h2 {
  font-size: 24px;
}
@media (max-width: 600px) {
  .records :deep(.el-drawer__body) {
    padding: 14px;
  }
  .snapshot {
    padding: 0 0 20px;
  }
  .person .avatar {
    height: 42px;
    width: 42px;
    font-size: 20px;
  }
  .person .download {
    padding: 6px 10px;
    font-size: 14px;
  }
  .inbox-filters {
    gap: 7px;
  }
}

.columns,
.institution,
.position {
  display: none;
}
@media (min-width: 1020px) {
  .received .record,
  .columns {
    display: grid;
    grid-template-columns: 42px minmax(0, 0.8fr) minmax(0, 1.25fr) 180px minmax(0, 1.15fr) 92px 18px;
    align-items: center;
    gap: 16px;
    padding: 18px 24px;
  }
  .columns {
    background: #edf6f2;
    color: #31423d;
    font-weight: 600;
    padding-block: 14px;
  }
  .columns span:first-child {
    grid-column: 1/3;
  }
  .institution,
  .position {
    display: grid;
    overflow-wrap: anywhere;
    font-size: 15px;
  }
  .institution span + span {
    color: #5a7067;
    font-size: 14px;
  }
  .received .state {
    justify-self: start;
  }
  .received .record-text .compact {
    display: none;
  }
}
</style>
