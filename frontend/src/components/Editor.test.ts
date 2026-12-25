// @vitest-environment happy-dom
import { EditorView } from '@codemirror/view'
import { afterEach, beforeEach, expect, it } from 'vitest'
import { createApp, type App } from 'vue'
import { Awareness } from 'y-protocols/awareness'
import * as Y from 'yjs'
import Editor from './Editor.vue'

let app: App
let doc: Y.Doc
let text: Y.Text
let view: EditorView
let full: boolean[]

beforeEach(() => {
  doc = new Y.Doc()
  text = doc.getText('content')
  const page = document.createElement('div')
  document.body.append(page)
  full = []
  app = createApp(Editor, { text, awareness: new Awareness(doc), readOnly: false, onFull: (now: boolean) => full.push(now) })
  app.mount(page)
  view = EditorView.findFromDOM(page)!
})
afterEach(() => {
  app.unmount()
  doc.destroy()
})

const type = (insert: string) => view.dispatch({ changes: { from: view.state.doc.length, insert }, userEvent: 'input.type' })
const key = (init: KeyboardEventInit) => view.contentDOM.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }))
const command = (inputType: string) => view.contentDOM.dispatchEvent(new InputEvent('beforeinput', { bubbles: true, cancelable: true, inputType }))

/** Somebody else adds text at the end. */
function remote(insert: string) {
  const other = new Y.Doc()
  Y.applyUpdate(other, Y.encodeStateAsUpdate(doc))
  other.getText('content').insert(text.length, insert)
  Y.applyUpdate(doc, Y.encodeStateAsUpdate(other), 'server')
}

it.each([
  ['Ctrl+U', () => key({ key: 'u', keyCode: 85, ctrlKey: true })],
  ['Cmd+U', () => key({ key: 'u', keyCode: 85, metaKey: true })],
  ['Alt+U', () => key({ key: 'u', keyCode: 85, altKey: true })],
  ['the undo of the browser', () => command('historyUndo')],
  ['the undo of the browser and its redo', () => [command('historyUndo'), command('historyRedo')]],
])('does not take back what others wrote: %s', (_, action) => {
  type('mine ')
  remote('theirs')
  for (let i = 0; i < 3; i++) action()
  expect(text.toString()).toContain('theirs')
  expect(view.state.doc.toString()).toBe(text.toString())
})

it('takes back and repeats the own changes', () => {
  type('mine ')
  remote('theirs')
  command('historyUndo')
  expect(text.toString()).toBe('theirs')
  command('historyRedo')
  expect(text.toString()).toBe('mine theirs')
})

it('refuses an insertion that makes the text too large, but none of others', () => {
  type('ก'.repeat(1_300_000)) // three bytes each
  type('ก'.repeat(100_000))
  expect(text.length).toBe(1_300_000)
  type('x')
  expect(full).toEqual([false, true, false])

  remote('ก'.repeat(100_000))
  type('x')
  expect(text.length).toBe(1_400_001)
  expect(view.state.doc.length).toBe(1_400_001)
  view.dispatch({ changes: { from: 0, to: 100_000 } })
  type('x')
  expect(text.length).toBe(1_300_002)
  expect(full).toEqual([false, true, false, true, false, false])
})
