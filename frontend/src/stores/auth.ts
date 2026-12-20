import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { request, setSession } from '../api/client'

export type Role = 'STUDENT' | 'HR'
interface User {
  id: string
  email: string
  role: Role
}
export function home(role?: Role) {
  return role === 'HR' ? '/hr/jobs' : '/jobs'
}

export const useAuth = defineStore('auth', () => {
  const user = ref<User>()
  const profileName = ref('')
  const initialFilters = () => ({ city: '', category: '', q: '', sort: 'new' })
  const browse = ref(initialFilters()),
    browsePage = ref(1)
  const router = useRouter()
  const expired = ref(false)
  function logout(timeout = false) {
    setSession('', () => {})
    browse.value = initialFilters()
    browsePage.value = 1
    user.value = undefined
    profileName.value = ''
    expired.value = timeout
    void router.replace('/login')
  }
  async function signIn(email: string, password: string, role?: Role) {
    const endpoint = role ? 'register' : 'login'
    const result = await request<{ user: User; token: string }>('/auth/' + endpoint, 'POST', {
      email,
      password,
      role,
    })
    setSession(result.token, () => logout(true))
    expired.value = false
    profileName.value = ''
    user.value = result.user
    await router.replace(home(result.user.role))
  }
  return { user, profileName, browse, browsePage, expired, logout, signIn }
})
