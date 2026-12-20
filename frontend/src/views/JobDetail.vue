<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { tagsFor } from './jobDisplay'
import { useRoute } from 'vue-router'
import { ArrowLeft, MapPin, FileText, CircleCheck, Send } from '@lucide/vue'
import { ElSkeleton, ElDialog, ElButton } from 'element-plus'
import type { Job } from '../api/jobs'
import { request, ApiError } from '../api/client'
import { apply, timeLabel } from '../api/applications'
import { getResume, type Resume } from '../api/resume'
const route = useRoute()
const data = ref<Job>(),
  resume = ref<Resume>(),
  error = ref(''),
  issue = ref(''),
  confirming = ref(false),
  sending = ref(false),
  sent = ref(false)
async function load() {
  error.value = issue.value = ''
  data.value = undefined
  try {
    const job = await request<Job>('/jobs/' + encodeURIComponent(String(route.params.id)))
    if (!job.applied) resume.value = await getResume()
    data.value = job
  } catch (e) {
    error.value = (e as Error).message
  }
}
function review() {
  issue.value = ''
  confirming.value = true
}
async function submit() {
  if (sending.value || !data.value || data.value.applied || !resume.value?.confirmed) return
  sending.value = true
  try {
    await apply(data.value.id, resume.value.revision)
    data.value.applied = sent.value = true
  } catch (e) {
    issue.value = (e as Error).message
    if (e instanceof ApiError && e.status === 409) {
      const reason = issue.value
      await load()
      if (!data.value?.applied) issue.value = reason
    }
  } finally {
    confirming.value = false
    sending.value = false
  }
}
onMounted(load)
</script>
<template>
  <main class="wrap detail">
    <RouterLink class="back" to="/jobs"><ArrowLeft :size="17" />返回岗位列表</RouterLink>
    <section v-if="error" role="alert" class="empty">
      {{ error }} <button @click="load">重试</button>
    </section>
    <article v-else-if="data" class="sheet">
      <h1>{{ data.title }}</h1>
      <div class="meta">
        <MapPin :size="16" />{{ data.city
        }}<span>更新于 {{ new Date(data.updatedAt).toLocaleDateString('zh-CN') }}</span>
      </div>
      <div class="skills">
        <span class="badge" v-for="tag in tagsFor(data)" :key="tag">{{ tag }}</span>
      </div>
      <h2>岗位职责</h2>
      <p>{{ data.description }}</p>
      <h2>任职要求</h2>
      <p>{{ data.requirements }}</p>
      <section class="apply-box" aria-label="岗位投递">
        <template v-if="data.applied">
          <div role="status">
            <strong><CircleCheck :size="20" />已投递</strong>
            <p>
              {{
                sent
                  ? '投递成功，HR 可以查看本次投递的简历。'
                  : '可在投递记录中查看进度和当时的简历。'
              }}
            </p>
          </div>
          <RouterLink to="/applications" class="primary">查看我的投递</RouterLink>
        </template>
        <template v-else-if="!resume?.confirmed">
          <div>
            <strong><FileText :size="20" />还没有正式简历</strong>
            <p>
              {{
                resume?.draft
                  ? '已有一份草稿，请先确认简历。'
                  : '上传简历并确认后，就可以投递这个岗位。'
              }}
            </p>
          </div>
          <RouterLink to="/resume" class="primary">{{
            resume?.draft ? '去确认简历' : '去完善简历'
          }}</RouterLink>
        </template>
        <template v-else>
          <div>
            <strong><FileText :size="20" />正式版 · {{ resume.confirmed.fields.name }}</strong>
            <p>
              {{ resume.confirmed.filename }} · {{ timeLabel(resume.confirmed.updatedAt) }} 确认
            </p>
            <p v-if="resume.draft">
              新草稿尚未确认，本次不会发送。<RouterLink to="/resume">去核对草稿</RouterLink>
            </p>
          </div>
          <button class="primary" :disabled="sending" @click="review">
            <Send :size="16" />投递简历
          </button>
        </template>
      </section>
      <p v-if="issue" role="alert" class="warning">
        {{ issue }} <button class="retry" @click="load">刷新岗位</button>
      </p>
    </article>
    <ElSkeleton v-else :rows="6" animated />
    <ElDialog
      v-model="confirming"
      title="确认投递"
      width="min(460px,92%)"
      :close-on-click-modal="false"
      :show-close="!sending"
      :close-on-press-escape="!sending"
    >
      <template v-if="resume?.confirmed">
        <p class="recipient">将正式简历发送给「{{ data?.title }}」的招聘方</p>
        <div class="file">{{ resume.confirmed.fields.name }} · {{ resume.confirmed.filename }}</div>
        <p>
          HR 可以查看已确认的表单和上传原件。每个岗位只能投递一次，之后修改简历不会更新这条记录。
        </p>
      </template>
      <template #footer
        ><ElButton :disabled="sending" @click="confirming = false">取消</ElButton>
        <ElButton type="primary" :loading="sending" @click="submit">确认投递</ElButton></template
      >
    </ElDialog>
  </main>
</template>
<style scoped>
.skills {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.apply-box,
.file {
  background: #eff8f3;
  border: 1px solid #d9ece3;
  padding: 20px;
  border-radius: 13px;
  margin-top: 32px;
  overflow-wrap: anywhere;
}
.apply-box {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
}
.apply-box div {
  min-width: 0;
  flex: 1 1 270px;
}
.apply-box strong {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #07654f;
  font-size: 17px;
}
.apply-box p {
  font-size: 14px;
  line-height: 1.65;
  margin-top: 6px;
  color: #49665d;
}
.apply-box p a,
.retry {
  color: #08775e;
  font-weight: 600;
  border: none;
  background: none;
}
.file {
  margin: 16px 0;
  color: #175646;
  font-weight: 600;
  padding: 14px;
}
.recipient {
  font-size: 16px;
  color: #213932;
}
@media (max-width: 550px) {
  .apply-box {
    padding: 16px;
  }
  .apply-box .primary {
    width: 100%;
  }
}
</style>
