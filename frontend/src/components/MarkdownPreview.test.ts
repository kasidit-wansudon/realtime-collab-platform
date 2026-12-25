// @vitest-environment jsdom
// (the sanitizer does not work in happy-dom)
import { afterEach, expect, it } from 'vitest'
import { createApp, type App } from 'vue'
import MarkdownPreview from './MarkdownPreview.vue'

let app: App
afterEach(() => app.unmount())

function preview(content: string) {
  const page = document.createElement('div')
  app = createApp(MarkdownPreview, { content })
  app.mount(page)
  return page.querySelector('.prose')!
}

it('does not let a document imitate or cover the page', () => {
  const html = preview(`
<div style="position:fixed;inset:0" class="fixed inset-0 z-40 bg-white">
<h1>Session expired</h1>
<form action="http://elsewhere/" method="post"><input name="password" type="password"><input>
<textarea></textarea><select><option>x</option></select><button>Sign in</button></form>
</div>
<style>body { display: none }</style>
<dialog open>Sign in</dialog>
<div popover>Sign in</div>`)
  expect(html.textContent).toContain('Session expired')
  expect(html.querySelectorAll('form, input, textarea, select, button, style, dialog, [style], [class], [popover]')).toHaveLength(0)
})

it('keeps what Markdown makes', () => {
  const html = preview('# Title\n\n- [x] done\n- [ ] open\n\n| a | b |\n|:-:|---|\n| 1 | 2 |\n\n[link](https://example.com) `code`\n\n```js\nlet a\n```')
  expect([...html.querySelectorAll('input')].map((i) => [i.type, i.disabled, i.checked])).toEqual([
    ['checkbox', true, true],
    ['checkbox', true, false],
  ])
  for (const tag of ['h1', 'ul', 'td[align=center]', 'a[href="https://example.com"]', 'code', 'pre']) {
    expect(html.querySelector(tag), tag).not.toBeNull()
  }
})
