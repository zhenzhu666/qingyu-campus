<script setup lang="ts">
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  Mail,
  LockKeyhole,
  Eye,
  EyeOff,
  ArrowRight,
  GraduationCap,
  BriefcaseBusiness,
} from '@lucide/vue'
import { useAuth, type Role } from '../stores/auth'

const register = useRoute().path === '/register'
const auth = useAuth()
const email = ref(''),
  password = ref(''),
  role = ref<Role>('STUDENT')
const show = ref(false),
  busy = ref(false),
  error = ref('')
async function submit() {
  if (busy.value) return
  error.value = ''
  auth.expired = false
  if (!email.value.trim() || !password.value.trim()) {
    error.value = '请输入邮箱和密码'
    return
  }
  if (register && (Array.from(password.value).length < 8 || Array.from(password.value).length > 72)) {
    error.value = '密码长度应为 8 至 72 个字符'
    return
  }
  busy.value = true
  try {
    await auth.signIn(email.value.trim(), password.value, register ? role.value : undefined)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <main class="access">
    <section class="scene">
      <div class="brand"><img src="/mark.svg" width="42" height="42" alt="" />青屿校招</div>
      <div class="slogan">下一站，<br />从校园出发<span>。</span></div>
      <img src="/campus.png" class="campus" alt="" />
    </section>
    <section class="access-body">
      <form class="auth-form" @submit.prevent="submit">
        <h1>{{ register ? '创建账号' : '欢迎回来' }}</h1>
        <p>{{ register ? '选择身份，注册你的青屿校招账号' : '登录青屿校招，查看或发布校园岗位' }}</p>
        <div v-if="register" class="role-options" role="radiogroup" aria-label="注册身份">
          <label :class="{ selected: role === 'STUDENT' }"
            ><input v-model="role" type="radio" name="role" value="STUDENT" /><GraduationCap
              :size="21"
            />学生</label
          >
          <label :class="{ selected: role === 'HR' }"
            ><input v-model="role" type="radio" name="role" value="HR" /><BriefcaseBusiness
              :size="19"
            />HR</label
          >
        </div>
        <label class="field-title" for="mail">邮箱</label>
        <div class="field">
          <Mail :size="19" /><input
            id="mail"
            required
            v-model="email"
            type="email"
            maxlength="254"
            autocomplete="email"
            placeholder="请输入邮箱地址"
          />
        </div>
        <label class="field-title" for="pwd">密码</label>
        <div class="field">
          <LockKeyhole :size="19" /><input
            id="pwd"
            required
            v-model="password"
            :type="show ? 'text' : 'password'"
            :autocomplete="register ? 'new-password' : 'current-password'"
            :placeholder="register ? '请设置 8 至 72 位密码' : '请输入密码'"
          />
          <button
            class="eye"
            :aria-label="show ? '隐藏密码' : '显示密码'"
            type="button"
            @click="show = !show"
          >
            <EyeOff v-if="show" :size="19" /><Eye v-else :size="19" />
          </button>
        </div>
        <div class="warning" role="alert" v-if="error || auth.expired">
          {{ error || '登录已失效，请重新登录' }}
        </div>
        <button type="submit" :disabled="busy" class="primary submit">
          {{ busy ? '请稍候…' : register ? '注册并登录' : '登录' }}<ArrowRight :size="19" />
        </button>
        <div class="switch">
          {{ register ? '已有账号？' : '还没有账号？'
          }}<RouterLink :to="register ? '/login' : '/register'">{{
            register ? '返回登录' : '立即注册'
          }}</RouterLink>
        </div>
      </form>
    </section>
  </main>
</template>
