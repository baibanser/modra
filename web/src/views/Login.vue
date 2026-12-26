<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchCaptcha } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { safeRedirect } from '@/utils/format'

const auth = useAuthStore()
const app = useAppStore()
const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const captcha = ref('')
const keeplogin = ref(false)
const captchaImg = ref('')
const error = ref('')
const loading = ref(false)
const avatarSrc = '/admin/fa-assets/img/avatar.png'
const loginHeadSrc = '/admin/fa-assets/img/login-head.png'

async function loadCaptcha() {
  if (!auth.captchaEnabled) return
  try {
    const res = await fetchCaptcha()
    captchaImg.value = res.img
  } catch (e) {
    error.value = e instanceof Error ? e.message : '验证码加载失败'
  }
}

onMounted(async () => {
  app.applyLayout(auth.layout)
  await loadCaptcha()
})

async function submit() {
  if (loading.value) return
  error.value = ''
  if (!username.value.trim() || !password.value) {
    error.value = '请输入用户名和密码'
    return
  }
  if (auth.captchaEnabled && !captcha.value.trim()) {
    error.value = '请输入验证码'
    return
  }
  loading.value = true
  try {
    await auth.login({
      username: username.value.trim(),
      password: password.value,
      captcha: auth.captchaEnabled ? captcha.value.trim() : '',
      keeplogin: keeplogin.value ? 1 : 0
    })
    app.applyLayout(auth.layout)
    const raw = typeof route.query.url === 'string' ? route.query.url : ''
    await router.replace(safeRedirect(raw))
  } catch (e) {
    error.value = e instanceof Error ? e.message : '登录失败'
    captcha.value = ''
    await loadCaptcha()
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="modra-login">
    <div class="container">
      <div class="login-wrapper">
        <div class="login-screen">
          <div class="well">
            <div class="login-head">
              <img :src="loginHeadSrc" alt="">
            </div>
            <div class="login-form">
              <img id="profile-img" class="profile-img-card" :src="avatarSrc" alt="avatar">
              <p id="profile-name" class="profile-name-card" />
              <form id="login-form" autocomplete="off" @submit.prevent="submit">
                <div id="errtips" :class="error ? 'alert alert-danger' : 'hide'" role="alert">{{ error }}</div>
                <div class="input-group">
                  <div class="input-group-addon"><span class="glyphicon glyphicon-user" aria-hidden="true" /></div>
                  <input
                    v-model="username"
                    type="text"
                    id="pd-form-username"
                    class="form-control"
                    name="username"
                    placeholder="用户名"
                    autocomplete="off"
                    maxlength="20"
                  >
                </div>
                <div class="input-group">
                  <div class="input-group-addon"><span class="glyphicon glyphicon-lock" aria-hidden="true" /></div>
                  <input
                    v-model="password"
                    type="password"
                    id="pd-form-password"
                    class="form-control"
                    name="password"
                    placeholder="密码"
                    autocomplete="off"
                    maxlength="30"
                  >
                </div>
                <div v-if="auth.captchaEnabled" class="input-group">
                  <div class="input-group-addon"><span class="glyphicon glyphicon-option-horizontal" aria-hidden="true" /></div>
                  <input
                    v-model="captcha"
                    type="text"
                    name="captcha"
                    class="form-control"
                    placeholder="验证码"
                    autocomplete="off"
                    maxlength="4"
                  >
                  <span class="input-group-addon modra-login__captcha-addon">
                    <img
                      class="modra-login__captcha-img"
                      :src="captchaImg"
                      alt="验证码"
                      title="点击刷新验证码"
                      @click="loadCaptcha"
                    >
                  </span>
                </div>
                <div class="form-group checkbox">
                  <label class="inline" for="keeplogin" title="保持登录有效时长（小时）">
                    <input id="keeplogin" v-model="keeplogin" type="checkbox" name="keeplogin" value="1">
                    保持会话
                  </label>
                </div>
                <div class="form-group">
                  <button type="submit" class="btn btn-success btn-lg btn-block modra-login__submit" :disabled="loading">
                    {{ loading ? '登录中...' : '登 录' }}
                  </button>
                </div>
              </form>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
