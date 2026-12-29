<script setup>
import { nextTick, ref } from 'vue'

const url = ref('')
const shortUrl = ref('')
const error = ref('')
const busy = ref(false)
const copied = ref(false)
const copyMessage = ref('')
const resultInput = ref(null)

async function shorten() {
  if (busy.value) return

  error.value = ''
  shortUrl.value = ''
  copied.value = false
  copyMessage.value = ''

  const value = url.value.trim()
  if (!/^https?:\/\//i.test(value)) {
    error.value = '請輸入以 https:// 或 http:// 開頭的完整網址。'
    return
  }

  busy.value = true
  try {
    const response = await fetch('/api/links', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: value }),
      signal: AbortSignal.timeout(12_000),
    })
    const data = await response.json().catch(() => null)
    if (!response.ok || typeof data?.shortUrl !== 'string') {
      throw new Error(data?.error || '暫時無法建立短網址，請稍後重試。')
    }
    shortUrl.value = data.shortUrl
    await nextTick()
    resultInput.value?.focus()
  } catch (cause) {
    error.value = cause.name === 'TypeError' || cause.name === 'TimeoutError'
      ? '無法連線至短網址服務，請稍後重試。'
      : cause.message
  } finally {
    busy.value = false
  }
}

async function copyLink() {
  const link = shortUrl.value
  try {
    await navigator.clipboard.writeText(link)
    if (shortUrl.value !== link) return
    copied.value = true
    copyMessage.value = '短網址已複製。'
  } catch {
    if (shortUrl.value !== link) return
    resultInput.value?.focus()
    resultInput.value?.select()
    copyMessage.value = '已選取短網址，請使用裝置的複製功能。'
  }
}
</script>

<template>
  <div class="page">
    <header class="site-header">
      <div class="brand" aria-label="短徑 Shortpath">
        <span class="brand-mark" aria-hidden="true">↗</span>
        <span>短徑<span class="brand-english">SHORTPATH</span></span>
      </div>
    </header>

    <main class="workspace">
      <div class="visual" aria-hidden="true">
        <div class="visual-grid"></div>
        <div class="orbit orbit-outer"></div>
        <div class="orbit orbit-inner"></div>
        <span class="node node-top"></span>
        <span class="node node-bottom"></span>
        <div class="route">
          <span class="route-in"></span>
          <span class="route-out"></span>
          <span class="route-arrow">↗</span>
        </div>
      </div>

      <section class="content" aria-labelledby="page-title">
        <h1 id="page-title">短網址<br /><span>產生器<span class="title-dot">.</span></span></h1>
        <p class="intro">貼上長網址，產生可直接分享的短網址。</p>

        <form class="link-form" @submit.prevent="shorten" novalidate>
          <label for="destination">長網址</label>
          <div class="input-wrap">
            <span class="link-icon" aria-hidden="true"></span>
            <input
              id="destination"
              v-model="url"
              type="url"
              name="url"
              placeholder="https://example.com/your-long-link"
              autocomplete="url"
              autocapitalize="off"
              spellcheck="false"
              maxlength="4096"
              required
              :aria-invalid="Boolean(error)"
              :aria-describedby="error ? 'form-error' : undefined"
            />
          </div>
          <p v-if="error" id="form-error" class="error" role="alert">{{ error }}</p>
          <button class="submit" type="submit" :disabled="busy">
            {{ busy ? '正在建立…' : '產生短網址' }}
            <span aria-hidden="true">↗</span>
          </button>
        </form>

        <section v-if="shortUrl" class="result" aria-label="產生結果">
          <label for="short-url">你的短網址</label>
          <div class="result-row">
            <input id="short-url" ref="resultInput" :value="shortUrl" readonly />
            <button class="copy" type="button" @click="copyLink">{{ copied ? '已複製' : '複製' }}</button>
          </div>
          <div class="result-actions">
            <a :href="shortUrl" target="_blank" rel="noopener noreferrer">開啟短網址 <span aria-hidden="true">↗</span></a>
            <span role="status">{{ copyMessage }}</span>
          </div>
        </section>
      </section>
    </main>
  </div>
</template>
