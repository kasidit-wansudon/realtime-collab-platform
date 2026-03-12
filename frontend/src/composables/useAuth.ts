import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

export function useAuth() {
  const store = useAuthStore()
  const router = useRouter()

  const isAuthenticated = computed(() => store.isAuthenticated)
  const user = computed(() => store.user)

  async function login(email: string, password: string) {
    await store.login(email, password)
    await store.fetchUser()
    const redirect = router.currentRoute.value.query.redirect as string
    await router.push(redirect || '/')
  }

  async function register(email: string, password: string, name: string) {
    await store.register(email, password, name)
    await store.fetchUser()
    await router.push('/')
  }

  function loginWithGoogle() {
    store.loginWithGoogle()
  }

  async function logout() {
    store.logout()
    await router.push('/login')
  }

  return {
    isAuthenticated,
    user,
    login,
    register,
    loginWithGoogle,
    logout,
  }
}
