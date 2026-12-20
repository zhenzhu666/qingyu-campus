<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { Sparkles, CircleCheck, TriangleAlert, LoaderCircle } from '@lucide/vue'
import { request, openAnalysis, ApiError } from '../api/client'
import { readAnalysis, type Analysis } from '../api/stream'
const props = defineProps<{ path: string }>()
const info = ref<Analysis>(),
  busy = ref(false),
  stage = ref(''),
  issue = ref('')
const controller = new AbortController()
const progress: Record<string, string> = {
  snapshot: '已读取投递快照',
  request: '正在请求模型',
  validate: '正在核对分析内容',
  save: '正在保存结果',
}
const reasons: Record<string, string> = {
  MODEL_AUTH: '模型认证失败，请检查服务密钥。',
  MODEL_BALANCE: '模型账户余额不足。',
  MODEL_NOT_CONFIGURED: '服务尚未配置模型。',
  INVALID_OUTPUT: '模型未返回完整的四项分析。',
  TIMEOUT: '模型响应超时。',
  CANCELLED: '上次连接已中断。',
  EXPIRED: '上次分析已超时。',
  RATE_LIMIT: '模型请求过于频繁，请稍后再试。',
  MODEL_UNAVAILABLE: '模型服务暂时不可用。',
}
const groups = [
  { key: 'highlights', label: '匹配亮点', icon: CircleCheck, empty: '暂未发现有材料支撑的亮点' },
  { key: 'gaps', label: '匹配差距', icon: TriangleAlert, empty: '暂未发现明确差距' },
] as const
async function query() {
  if (controller.signal.aborted) return
  busy.value = true
  issue.value = ''
  try {
    info.value = await request<Analysis>(props.path)
  } catch (e) {
    issue.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function start() {
  if (busy.value) return
  busy.value = true
  stage.value = '正在连接'
  issue.value = ''
  try {
    const body = await openAnalysis(
      props.path,
      AbortSignal.any([controller.signal, AbortSignal.timeout(65000)]),
    )
    const out = await readAnalysis(body, (s) => {
      stage.value = progress[s] || '正在分析'
    })
    if (out.errorCode === 'STREAM_INTERRUPTED') await query()
    else info.value = out
  } catch (e) {
    if (controller.signal.aborted) return
    await query()
    if (!issue.value && info.value?.state === 'IDLE')
      issue.value = e instanceof ApiError ? e.message : '连接中断，未取得结果。'
  } finally {
    busy.value = false
    stage.value = ''
  }
}
onMounted(query)
onUnmounted(() => controller.abort())
</script>
<template>
  <section aria-label="AI 匹配分析" class="analysis">
    <div class="match">
      <header>
        <Sparkles :size="24" />AI 匹配分析<small v-if="info?.model">{{
          info.model === 'mock' ? '模拟测试' : info.model
        }}</small>
      </header>
      <div v-if="busy" role="status" class="status">
        <LoaderCircle class="spin" :size="16" />{{ stage || '正在查询历史分析' }}
      </div>
      <div v-else-if="issue" role="alert">{{ issue }} <button @click="query">查询状态</button></div>
      <template v-else-if="info">
        <template v-if="info.result">
          <div class="score">
            <div
              class="ring"
              :style="{ '--value': info.result.score + '%' }"
              role="meter"
              aria-label="匹配分"
              aria-valuemin="0"
              aria-valuemax="100"
              :aria-valuenow="info.result.score"
            >
              <strong>{{ info.result.score }}</strong
              ><span>/ 100</span>
            </div>
            <div class="interpret">
              <h4>岗位匹配度</h4>
              <p>
                发现 {{ info.result.highlights.length }} 项匹配亮点，{{
                  info.result.gaps.length
                }}
                项差距待核实。建议结合下方
                {{ info.result.questions.length }} 道问题进一步了解候选人。
              </p>
              <small>分析仅供参考，请结合原件核实</small>
            </div>
          </div>
          <div class="compare">
            <section class="group" :class="g.key" v-for="g in groups" :key="g.key">
              <h4><component :is="g.icon" :size="19" />{{ g.label }}</h4>
              <ul v-if="info.result[g.key].length">
                <li v-for="(text, i) in info.result[g.key]" :key="i">{{ text }}</li>
              </ul>
              <span v-else>{{ g.empty }}</span>
            </section>
          </div>
        </template>
        <div v-else-if="info.state === 'RUNNING'" role="status">
          已有分析正在进行。<button @click="query">查询状态</button>
        </div>
        <div v-else-if="!info.model">当前未启用模型，仍可查看简历和下载原件。</div>
        <template v-else>
          <div v-if="info.state === 'FAILED'" role="alert">
            {{ reasons[info.errorCode] || '未能完成分析。' }} 重试可能再次计费。
          </div>
          <div v-else-if="info.model === 'mock'">本次使用模拟数据，不调用外部模型。</div>
          <div v-else>
            将投递时的岗位要求及脱敏后的教育、技能、项目经历发送至
            DeepSeek。请先核对材料并确认已获授权，调用按用量计费。
          </div>
          <button class="start" @click="start">
            {{ info.state === 'FAILED' ? '重试分析' : '开始分析' }}
          </button>
        </template>
      </template>
    </div>
    <section v-if="!busy && !issue && info?.result" class="questions">
      <h4>建议面试问题</h4>
      <ol>
        <li v-for="(q, i) in info.result.questions" :key="i">
          <span>{{ String(i + 1).padStart(2, '0') }}</span
          >{{ q }}
        </li>
      </ol>
    </section>
  </section>
</template>
<style scoped>
.analysis {
  margin: 22px 0;
  color: #1e302c;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.match,
.questions {
  border: 1px solid #d1e2dc;
  border-radius: 14px;
  padding: 20px;
}
header,
.status,
.score,
h4 {
  display: flex;
  align-items: center;
  gap: 10px;
}
header,
h4 {
  font-weight: 700;
  color: #121c19;
}
header {
  margin-bottom: 16px;
  font-size: 22px;
  flex-wrap: wrap;
}
header svg {
  color: #00835e;
}
small {
  color: #63736e;
  font-weight: 400;
  font-size: 13px;
  display: block;
}
header small {
  margin-left: auto;
  color: var(--green);
  border: 1px solid #61a691;
  background: white;
  padding: 2px 11px;
  border-radius: 8px;
}
button {
  border: 0;
  color: #046c55;
  font-weight: 600;
  background: none;
  padding: 4px 8px;
}
.start {
  margin-top: 12px;
  border-radius: 9px;
  padding: 7px 16px;
  background: #08775e;
  color: white;
}
.start:hover {
  background: #065846;
}

.score {
  gap: clamp(20px, 3vw, 42px);
  margin: 10px 12px 24px;
}
.ring {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  isolation: isolate;
  flex: none;
  width: 142px;
  aspect-ratio: 1;
  border-radius: 50%;
  background: conic-gradient(#00995d var(--value), #dbf4e9 0);
}
.ring:before {
  content: '';
  position: absolute;
  inset: 12px;
  border-radius: 50%;
  background: white;
  z-index: -1;
}
.ring strong {
  font-size: 46px;
  line-height: 1.18;
  color: #111;
}
.ring span {
  font-size: 15px;
  color: #586969;
}
.interpret {
  padding-left: clamp(15px, 2.5vw, 36px);
  border-left: 1px solid #bfd7ce;
}
.interpret p {
  color: #1a2925;
  margin: 6px 0 10px;
}
h4 {
  font-size: 20px;
  margin: 0;
}
.compare {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.group {
  border-radius: 12px;
  background: #e8f8ef;
  padding: 16px;
  color: #122b22;
}
.group h4,
.group li::marker {
  color: #007b4a;
}
.group h4 {
  font-size: 18px;
  margin-bottom: 6px;
}
.gaps {
  background: #fff6e6;
}
.gaps h4,
.gaps li::marker {
  color: #a95c00;
}
ul {
  margin: 0;
  padding-left: 19px;
}
ul li + li {
  margin-top: 6px;
}
.questions {
  margin-top: 16px;
  padding-bottom: 8px;
}
ol {
  margin: 5px 0 0;
  padding: 0;
}
ol li {
  display: flex;
  gap: 15px;
  padding: 11px 0;
  align-items: baseline;
}
ol li + li {
  border-top: 1px solid #ddebe6;
}
ol span {
  font-weight: 650;
  color: var(--green);
  font-size: 14px;
  background: #dbf6e9;
  border-radius: 50%;
  min-width: 30px;
  text-align: center;
  line-height: 30px;
}
@media (max-width: 620px) {
  .match,
  .questions {
    padding: 14px;
  }
  header {
    font-size: 18px;
  }
  header small {
    font-size: 12px;
    padding: 1px 6px;
  }
  .score {
    margin: 8px 0 16px;
    gap: 12px;
  }
  .ring {
    width: 90px;
  }
  .ring:before {
    inset: 8px;
  }
  .ring strong {
    font-size: 30px;
  }
  .ring span {
    font-size: 12px;
  }
  .interpret {
    padding-left: 10px;
  }
  .compare {
    grid-template-columns: 1fr;
  }
  h4,
  .group h4 {
    font-size: 17px;
  }
  .analysis {
    font-size: 14px;
  }
}
.spin {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
</style>
