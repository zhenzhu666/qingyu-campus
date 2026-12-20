<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, LogOut } from '@lucide/vue'
import { ClickOutside as vClickOutside } from 'element-plus'
import { useAuth, home } from './stores/auth'
const auth = useAuth()
const hr = computed(() => auth.user?.role === 'HR')
const label = computed(
  () => auth.profileName || auth.user?.email.split('@')[0] || (hr.value ? 'HR' : '同学'),
)
const menu = ref(false)
function close() {
  menu.value = false
}
function blur(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) close()
}
function logout() {
  close()
  auth.logout()
}
</script>
<template>
  <header v-if="auth.user" class="bar">
    <div class="bar-inner">
      <RouterLink class="brand" :to="home(auth.user.role)"
        ><img src="/mark.svg" width="42" alt="" />青屿校招</RouterLink
      >
      <nav v-if="!hr" aria-label="学生导航">
        <RouterLink to="/jobs" :class="{ active: $route.path.startsWith('/jobs') }"
          >校园岗位</RouterLink
        >
        <RouterLink to="/resume">我的简历</RouterLink>
        <RouterLink to="/applications">我的投递</RouterLink>
      </nav>
      <nav v-else aria-label="HR 导航">
        <RouterLink to="/hr/jobs">岗位管理</RouterLink>
        <RouterLink to="/hr/applications" :class="{ active: $route.path.endsWith('/applications') }"
          >收到的投递</RouterLink
        >
      </nav>
      <div class="account" v-click-outside="close" @keydown.esc="close" @focusout="blur">
        <button
          type="button"
          class="profile"
          aria-label="账号菜单"
          :aria-expanded="menu"
          @click="menu = !menu"
        >
          <span class="avatar">{{
            Array.from(label)
              .at(auth.profileName ? -1 : 0)
              ?.toUpperCase()
          }}</span>
          <span class="display">{{ label }}</span
          ><span v-if="hr" class="badge">HR</span><ChevronDown :size="18" />
        </button>
        <div class="account-pop" v-if="menu">
          <p>{{ auth.user.email }}</p>
          <button type="button" aria-label="退出登录" @click="logout">
            <LogOut :size="16" />退出登录
          </button>
        </div>
      </div>
    </div>
  </header>
  <RouterView :key="$route.path" />
</template>
<style scoped>
.brand {
  flex-shrink: 0;
  color: #092f25;
  font-size: clamp(22px, 1.9vw, 28px);
  gap: 10px;
}
nav {
  display: flex;
  align-self: stretch;
  gap: clamp(20px, 3.5vw, 54px);
  margin-left: clamp(24px, 3.8vw, 62px);
  font-size: 18px;
  font-weight: 600;
  white-space: nowrap;
}
nav a {
  display: flex;
  align-items: center;
  border-bottom: 4px solid transparent;
  padding-top: 4px;
}
nav .router-link-exact-active,
nav .active {
  color: var(--green);
  border-color: var(--green);
}
nav a:hover,
.profile:hover {
  color: var(--green);
}
.account {
  position: relative;
  margin-left: auto;
  min-width: 0;
}
.account button {
  background: none;
  border: 0;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 4px 0;
  color: inherit;
  font-weight: 600;
}
.profile {
  max-width: 100%;
  font-size: 17px;
}
.display {
  max-width: 14vw;
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.account-pop {
  position: absolute;
  z-index: 20;
  right: 0;
  top: calc(100% + 6px);
  padding: 14px 18px;
  background: white;
  border: 1px solid var(--line);
  box-shadow: 0 12px 28px #152f251a;
  border-radius: 12px;
  width: max-content;
  max-width: min(300px, 90vw);
}
.account-pop p {
  font-size: 14px;
  border-bottom: 1px solid var(--line);
  padding-bottom: 10px;
  margin-bottom: 6px;
}
.account-pop button:hover {
  color: var(--green);
}
@media (max-width: 900px) {
  .bar-inner {
    flex-wrap: wrap;
    height: auto;
    padding-top: 10px;
    gap: 6px;
  }
  nav {
    order: 1;
    width: 100%;
    margin: 0;
    height: 46px;
    font-size: 16px;
    gap: 26px;
  }
  .brand img,
  .avatar {
    width: 34px;
    height: 34px;
  }
  .account .profile {
    font-size: 15px;
    gap: 6px;
  }
  .display {
    max-width: 30vw;
  }
}
@media (max-width: 440px) {
  .display {
    display: none;
  }
}
</style>
