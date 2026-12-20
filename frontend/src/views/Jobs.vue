<script setup lang="ts">
import { computed, onMounted, ref, reactive } from 'vue'
import { ElPagination, ElSkeleton } from 'element-plus'
import { Search, MapPin, Layers, ChevronDown, FileText, Send, ArrowRight } from '@lucide/vue'
import { listJobs, type JobList } from '../api/jobs'
import { getResume, completion } from '../api/resume'
import { request } from '../api/client'
import type { RecordsPage } from '../api/applications'
import { useAuth } from '../stores/auth'
import { iconFor, tagsFor } from './jobDisplay'
const auth = useAuth(),
  owner = auth.user
const data = ref<JobList>(),
  loading = ref(true),
  error = ref('')
const input = ref(auth.browse.q),
  filters = reactive(auth.browse)
const categories = ['后端', '前端', '数据', '产品运营', '设计', '测试', '其他']
const active = computed(() => filters.q || filters.city || filters.category)
const percent = ref<number>(),
  progress = ref<RecordsPage>(),
  resumeError = ref(false),
  progressError = ref(false)
let revision = 0
async function load(page = 1) {
  const current = ++revision
  loading.value = true
  error.value = ''
  try {
    const result = await listJobs(page, false, filters)
    if (revision === current && auth.user === owner) {
      if (page > 1 && !result.items.length) {
        await load(1)
        return
      }
      data.value = result
      auth.browsePage = page
    }
  } catch (e) {
    if (revision === current) error.value = (e as Error).message
  } finally {
    if (revision === current) loading.value = false
  }
}
function search() {
  filters.q = input.value.trim()
  load()
}
function reset() {
  input.value = filters.city = filters.category = ''
  search()
}
async function resume() {
  resumeError.value = false
  try {
    const r = await getResume()
    if (auth.user !== owner) return
    auth.profileName = r.confirmed?.fields.name || r.draft?.fields.name || ''
    percent.value = completion((r.draft ?? r.confirmed)?.fields)
  } catch {
    resumeError.value = true
  }
}
async function counts() {
  progressError.value = false
  try {
    progress.value = await request<RecordsPage>('/me/applications?pageSize=1')
  } catch {
    progressError.value = true
  }
}
onMounted(() => {
  load(auth.browsePage)
  resume()
  counts()
})
</script>
<template>
  <main class="wrap discover">
    <section class="hero">
      <h1 aria-label="校园岗位">
        {{
          auth.profileName && auth.profileName.length <= 5 ? auth.profileName + '，' : ''
        }}今天想去哪里实习？
      </h1>
      <p>发现适合你的校园岗位</p>
    </section>
    <form class="surface job-search" role="search" @submit.prevent="search">
      <label class="term"
        ><Search /><input
          type="search"
          v-model="input"
          maxlength="100"
          placeholder="搜索岗位名称或技能"
          aria-label="搜索岗位名称或技能"
          @search="!input && filters.q && search()"
      /></label>
      <label
        ><MapPin /><select v-model="filters.city" aria-label="城市" @change="search">
          <option value="">全部城市</option>
          <option v-for="city in data?.cities" :key="city">{{ city }}</option></select
        ><ChevronDown
      /></label>
      <label
        ><Layers /><select v-model="filters.category" aria-label="岗位类别" @change="search">
          <option value="">岗位类别</option>
          <option v-for="c in categories" :key="c">{{ c }}</option></select
        ><ChevronDown
      /></label>
      <button class="primary" type="submit">搜索岗位</button>
    </form>
    <div class="columns">
      <section class="surface results" aria-label="岗位列表" :aria-busy="loading">
        <header>
          <h2>
            正在招聘 <span class="badge">{{ data?.total ?? '…' }}</span>
          </h2>
          <button v-if="active" class="plain" @click="reset">清空筛选</button>
          <label class="order"
            ><select aria-label="排序" v-model="filters.sort" @change="load()">
              <option value="new">最新创建</option>
              <option value="updated">最近更新</option>
              <option value="old">最早创建</option></select
            ><ChevronDown :size="16"
          /></label>
        </header>
        <ElSkeleton v-if="loading" :rows="4" animated />
        <div v-else-if="error" role="alert" class="empty">
          {{ error }} <button @click="load()">重试</button>
        </div>
        <div v-else-if="!data?.total" class="empty">
          {{ active ? '没有匹配的岗位，请调整搜索条件。' : '目前没有开放岗位，稍后再来看看。' }}
        </div>
        <template v-else>
          <RouterLink
            class="job-card"
            v-for="job in data.items"
            :key="job.id"
            :to="'/jobs/' + job.id"
          >
            <span class="glyph"
              ><component :is="iconFor(job.title)" :size="34" :stroke-width="1.8"
            /></span>
            <div class="description">
              <div class="title-row">
                <h3>{{ job.title }}</h3>
                <span v-if="job.applied" class="badge">已投递</span>
              </div>
              <div class="tags">
                <span class="location"><MapPin :size="17" />{{ job.city }}</span
                ><span class="skill" v-for="tag in tagsFor(job)" :key="tag">{{ tag }}</span>
              </div>
            </div>
            <span class="outline">查看详情</span>
          </RouterLink>
          <div class="pager" v-if="data.total > data.pageSize">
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
      <aside>
        <section class="surface">
          <h2><FileText />我的简历</h2>
          <template v-if="!resumeError"
            ><div class="pair">
              简历完整度 <strong>{{ percent === undefined ? '—' : percent + '%' }}</strong>
            </div>
            <progress aria-label="简历完整度" max="100" :value="percent"></progress
          ></template>
          <button class="plain" v-else @click="resume">读取失败，重试</button>
          <RouterLink to="/resume" class="plain"
            >{{ percent === 100 ? '查看简历' : '完善简历' }}<ArrowRight :size="20"
          /></RouterLink>
        </section>
        <section class="surface">
          <h2><Send />投递进度</h2>
          <button v-if="progressError" class="plain" @click="counts">读取失败，重试</button>
          <RouterLink v-else class="counts" to="/applications" aria-label="查看投递进度">
            <div class="pair">
              已投递<strong>{{ progress?.total ?? '—' }}</strong>
            </div>
            <div class="pair">
              已查看<strong>{{ progress?.viewed ?? '—' }}</strong>
            </div>
          </RouterLink>
        </section>
      </aside>
    </div>
  </main>
</template>
<style scoped src="./jobs.css"></style>
