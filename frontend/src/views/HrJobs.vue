<script setup lang="ts">
import { ref, onMounted, reactive, watch, onUnmounted } from 'vue'
import { ElPagination, ElSkeleton, ElDialog, ElMessage, ElButton } from 'element-plus'
import {
  Plus,
  BriefcaseBusiness,
  Megaphone,
  Files,
  Clock3,
  Search,
  ChevronRight,
  Ellipsis,
} from '@lucide/vue'
import { listJobs, type Job, type JobList, type Fields } from '../api/jobs'
import { iconFor } from './jobDisplay'
import { request } from '../api/client'

const data = ref<JobList>(),
  busy = ref(false),
  loading = ref(false),
  error = ref(''),
  dialogError = ref('')
const edit = ref(false),
  selected = ref<Job>(),
  target = ref<Job>(),
  confirming = ref(false)
const labels = { DRAFT: '草稿', OPEN: '招聘中', CLOSED: '已下架' }
const summary = [
  ['total', '全部岗位', BriefcaseBusiness],
  ['open', '招聘中', Megaphone],
  ['received', '收到简历', Files],
  ['pending', '待查看', Clock3],
] as const
const tabs = [
  ['', '全部'],
  ['OPEN', '招聘中'],
  ['DRAFT', '草稿'],
  ['CLOSED', '已下架'],
] as const
const term = ref(''),
  status = ref(''),
  more = ref('')
let revision = 0
let timer: ReturnType<typeof setTimeout>
watch(
  term,
  () => {
    clearTimeout(timer)
    timer = setTimeout(() => load(), 220)
  },
  { flush: 'sync' },
)
onUnmounted(() => clearTimeout(timer))
function choose(key: string) {
  status.value = key
  load()
}
const fields = reactive<Fields>({ title: '', city: '', description: '', requirements: '' })
async function load(page = 1): Promise<void> {
  const current = ++revision
  clearTimeout(timer)
  more.value = ''
  loading.value = true
  error.value = ''
  try {
    const result = await listJobs(page, true, { q: term.value.trim(), status: status.value })
    if (current !== revision) return
    if (page > 1 && !result.items.length) return await load(1)
    data.value = result
  } catch (e) {
    if (current === revision) error.value = (e as Error).message
  } finally {
    if (current === revision) loading.value = false
  }
}
function editor(job?: Job) {
  selected.value = job
  for (const k of Object.keys(fields) as (keyof Fields)[]) fields[k] = job?.[k] || ''
  dialogError.value = ''
  edit.value = true
}
function confirmDelete(job: Job) {
  more.value = ''
  target.value = job
  confirming.value = true
  dialogError.value = ''
}
async function mutate(method: string, id: string | undefined, body: unknown, notice: string) {
  if (busy.value) return
  busy.value = true
  dialogError.value = ''
  try {
    await request('/hr/jobs' + (id ? '/' + id : ''), method, body)
    edit.value = false
    confirming.value = false
    ElMessage.success(notice)
    if (method === 'POST') {
      term.value = ''
      status.value = ''
    }
    await load(method === 'POST' ? 1 : data.value?.page)
  } catch (e) {
    const message = (e as Error).message
    if (edit.value || confirming.value) dialogError.value = message
    else ElMessage.error(message)
  } finally {
    busy.value = false
  }
}
function save() {
  if (Object.values(fields).some((v) => !v.trim())) {
    dialogError.value = '请填写所有信息，不能只输入空格'
    return
  }
  return selected.value
    ? mutate('PATCH', selected.value.id, fields, '修改已保存')
    : mutate('POST', undefined, fields, '草稿已保存，点击上架即可发布')
}
function toggle(job: Job) {
  const open = job.status === 'OPEN'
  return mutate(
    'PATCH',
    job.id,
    { status: open ? 'CLOSED' : 'OPEN' },
    open ? '岗位已下架' : '岗位已上架',
  )
}
onMounted(() => load())
function reset() {
  term.value = ''
  choose('')
}
</script>

<template>
  <main class="wrap">
    <div class="page-heading">
      <div>
        <h1>岗位管理</h1>
        <p>管理招聘岗位，跟进候选人的投递进度。</p>
      </div>
      <button class="primary" @click="editor()" :disabled="busy">
        <Plus :size="18" />新建岗位
      </button>
    </div>
    <section class="summary" aria-label="招聘概况">
      <div v-for="[key, name, icon] in summary" :key="key" class="surface stat">
        <div>
          {{ name }}<strong>{{ data?.stats?.[key] ?? '—' }}</strong>
        </div>
        <span :class="key"><component :is="icon" :size="32" :stroke-width="1.7" /></span>
      </div>
    </section>
    <section class="surface management" :aria-busy="loading">
      <div class="tools">
        <div class="tabs" role="tablist" aria-label="岗位状态">
          <button
            v-for="[key, name] in tabs"
            :key="key"
            role="tab"
            :aria-selected="status === key"
            @click="choose(key)"
          >
            {{ name }}
          </button>
        </div>
        <label
          ><Search :size="20" /><input
            type="search"
            aria-label="搜索岗位"
            placeholder="搜索岗位"
            v-model="term"
            maxlength="100"
            @keydown.enter="load()"
        /></label>
      </div>
      <ElSkeleton v-if="loading" :rows="4" animated />
      <section v-else-if="error" class="empty" role="alert">
        {{ error }} <button @click="load()">重试</button>
      </section>
      <section class="empty" v-else-if="!data?.total">
        <template v-if="status || term"
          ><h2>没有符合条件的岗位</h2>
          <button @click="reset">清空筛选</button></template
        >
        <template v-else
          ><BriefcaseBusiness :size="32" color="#08775e" />
          <h2>还没有岗位</h2>
          <p>点击「新建岗位」，从一份草稿开始。</p></template
        >
      </section>
      <template v-else>
        <table>
          <thead>
            <tr>
              <th>岗位名称</th>
              <th>工作城市</th>
              <th>状态</th>
              <th>收到的投递</th>
              <th>更新时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr class="hr-row" v-for="j in data.items" :key="j.id">
              <td>
                <div class="name">
                  <span><component :is="iconFor(j.title)" :size="23" /></span
                  ><strong>{{ j.title }}</strong>
                </div>
              </td>
              <td>{{ j.city }}</td>
              <td>
                <span :class="['badge', j.status]">{{ labels[j.status] }}</span>
              </td>
              <td>
                <RouterLink
                  :aria-label="'收到的投递 · ' + j.applicationCount"
                  class="inbox"
                  :to="'/hr/jobs/' + j.id + '/applications'"
                  >{{ j.applicationCount }} 份 <ChevronRight :size="17"
                /></RouterLink>
              </td>
              <td>
                <time
                  :datetime="j.updatedAt"
                  :title="new Date(j.updatedAt).toLocaleString('zh-CN')"
                  >{{
                    new Date(j.updatedAt).toLocaleDateString('zh-CN', {
                      month: 'long',
                      day: 'numeric',
                    })
                  }}</time
                >
              </td>
              <td>
                <div class="operations" @keydown.esc="more = ''">
                  <button class="plain" :disabled="busy" @click="editor(j)">编辑</button>
                  <button class="plain" :disabled="busy" @click="toggle(j)">
                    {{ j.status === 'OPEN' ? '下架' : '上架' }}
                  </button>
                  <button
                    v-if="j.applicationCount"
                    class="dots"
                    disabled
                    aria-label="删除"
                    title="已有投递，只能下架，不能删除"
                  >
                    <Ellipsis />
                  </button>
                  <template v-else>
                    <button
                      class="dots"
                      aria-label="更多操作"
                      :aria-expanded="more === j.id"
                      @click="more = more === j.id ? '' : j.id"
                      @blur="
                        (e) => {
                          if (!(e.relatedTarget as HTMLElement)?.matches('.delete')) more = ''
                        }
                      "
                    >
                      <Ellipsis />
                    </button>
                    <button
                      v-if="more === j.id"
                      class="delete"
                      @blur="more = ''"
                      @click="confirmDelete(j)"
                      :disabled="busy"
                    >
                      删除
                    </button></template
                  >
                </div>
              </td>
            </tr>
          </tbody>
        </table>
        <div class="pager">
          <span>共 {{ data.total }} 个岗位</span>
          <ElPagination
            layout="prev,pager,next"
            :current-page="data.page"
            :page-size="data.pageSize"
            :total="data.total"
            :pager-count="5"
            @current-change="load"
          />
        </div>
      </template>
    </section>
    <ElDialog
      v-model="edit"
      :title="selected ? '编辑岗位' : '新建岗位'"
      width="min(92vw,570px)"
      top="6vh"
      :close-on-click-modal="false"
      :show-close="!busy"
      :close-on-press-escape="!busy"
      destroy-on-close
    >
      <form class="editor" @submit.prevent="save">
        <label
          >岗位名称<input
            required
            maxlength="100"
            v-model="fields.title"
            placeholder="例如：数据分析实习生"
        /></label>
        <label
          >工作城市<input required maxlength="40" v-model="fields.city" placeholder="例如：武汉"
        /></label>
        <label
          >岗位职责<textarea
            required
            rows="4"
            maxlength="5000"
            v-model="fields.description"
            placeholder="描述主要工作内容"
          ></textarea>
        </label>
        <label
          >任职要求<textarea
            required
            rows="4"
            maxlength="5000"
            v-model="fields.requirements"
            placeholder="说明所需技能和经验"
          ></textarea>
        </label>
        <p v-if="dialogError" role="alert" class="warning">{{ dialogError }}</p>
        <div class="footer">
          <ElButton :disabled="busy" @click="edit = false">取消</ElButton
          ><ElButton type="primary" native-type="submit" :loading="busy">{{
            selected ? '保存修改' : '保存草稿'
          }}</ElButton>
        </div>
      </form>
    </ElDialog>
    <ElDialog
      v-model="confirming"
      title="删除岗位"
      width="min(92vw,420px)"
      :close-on-click-modal="false"
      :show-close="!busy"
      :close-on-press-escape="!busy"
    >
      <p>确定删除「{{ target?.title }}」吗？删除后无法恢复。</p>
      <p v-if="dialogError" role="alert" class="warning">{{ dialogError }}</p>
      <template #footer
        ><ElButton :disabled="busy" @click="confirming = false">取消</ElButton
        ><ElButton
          type="danger"
          :loading="busy"
          @click="mutate('DELETE', target?.id, undefined, '岗位已删除')"
          >确认删除</ElButton
        ></template
      >
    </ElDialog>
  </main>
</template>
<style scoped src="./hr.css"></style>
