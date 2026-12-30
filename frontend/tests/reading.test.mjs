// 用 Vue 服务端渲染器和内存数据验证组件，不连接后端、浏览器或登录会话。
import { test, after } from 'node:test'
import assert from 'node:assert/strict'
import { webcrypto } from 'node:crypto'
import { createServer } from 'vite'
import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { ElButton, ID_INJECTION_KEY, ZINDEX_INJECTION_KEY } from 'element-plus'
import { createRouter, createMemoryHistory } from 'vue-router'

if (!globalThis.crypto) globalThis.crypto = webcrypto
const server = await createServer({
  server: { middlewareMode: true, hmr: false },
  optimizeDeps: { noDiscovery: true, include: [] },
  appType: 'custom',
  plugins: [{
    name: 'reading-component-fixtures',
    enforce: 'pre',
    load(id) {
      if (id.endsWith('/src/api/reading.ts')) return `
        export const calls = []
        export async function submitReading(q, value, requestId) {
          calls.push({kind:q.kind,value,requestId})
          return { correct:value === q.source.sense }
        }
        export async function queryReading(req) {
          calls.push(req)
          if (req.action === "practice") return {
            action:req.action, sources:[], steps:[], offset:0, more:false,
            quiz:[{kind:'cloze',source:{lemma:'address',occurrence_id:44},question:'Cities ____ extreme heat.'}]
          }
          return { action:req.action, sources:[], steps:[], offset:0, more:false,total:0,analyzed:0,message:"无结果" }
        }
      `
      if (id.endsWith('/src/api/index.ts')) return `
        export const api = {documents:async()=>[
          {id:7, filename:"City.txt",status:"completed"},
          {id:8, filename:"Trees.txt",status:"completed"},
          {id:9, filename:"Pending.txt",status:"processing"}
        ]}
      `
    },
  }],
})
after(() => server.close())
const load = async file => (await server.ssrLoadModule('/src/' + file + '.vue')).default
const Source = await load('components/ReadingSource')
const Quiz = await load('components/ReadingQuiz')
const Reading = await load('views/ReadingView')
const { calls } = await server.ssrLoadModule('/src/api/reading.ts')

// 在真实 setup 与模板之间注入要测试的用户操作，直接检查渲染结果与提交参数。
async function render(component, props, action, path='/reading') {
  const view = { ...component, async setup(p, ctx) {
    const state = await component.setup(p, ctx)
    if (action) await action(state)
    return state
  } }
  const router = createRouter({history:createMemoryHistory(),routes:[{path:'/reading',component:view},{path:'/documents',component:{}}]})
  await router.push(path)
  await router.isReady()
  const app = createSSRApp({render:()=>h(view,props)})
  app.provide(ID_INJECTION_KEY, {prefix: 22, current: 0})
  app.provide(ZINDEX_INJECTION_KEY, {current: 0})
  app.use(router)
  app.use(ElButton)
  return renderToString(app)
}
const row = {
  id:20,number:1,filename:'City.txt',document_id:7,occurrence_id:44,lemma:'address',
  before:'Cities ',form:'address',after:' extreme heat.',text:'Cities address extreme heat.',
  sense:'处理',clue:'宾语是问题',tags:['复合句'],parts:[{label:'主语',text:'Cities'}],note:'城市应对极端高温。',
}
test('页头的管理资料按钮保留文件夹图标和资料页链接',async()=>{
  const html=await render(Reading,{},state=>state.load(),'/reading?mode=agent')
  const header=html.match(/<header\b[^>]*>([\s\S]*?)<\/header>/)?.[1] ?? ''
  assert.match(header,/<a\b[^>]*href="\/documents"[^>]*>/)
  assert.match(header,/\bel-button--primary\b/)
  assert.match(header,/\bis-plain\b/)
  assert.match(header,/folder-icon[\s\S]*管理资料/)
})
test('原文词形、来源和拆解的显示状态',async()=>{
  const props={row,action:'syntax',disabled:false}
  const first=await render(Source,props)
  assert.match(first,/City.txt · 第 1 句/)
  assert.match(first,/mark[^>]*>address</)
  assert.doesNotMatch(first,/城市应对极端高温/)
  const detail=await render(Source,props,s=>{s.show.value=true})
  assert.match(detail,/城市应对极端高温/)
  assert.match(detail,/主语/)
})
test('提交前不展示解析，单题重复点击只记一次',async()=>{
  const q={source:row,kind:'sense',question:row.text,options:['地址','处理']}
  const props={ questions:[q] }
  const first=await render(Quiz,props)
  assert.doesNotMatch(first,/宾语是问题/)
  const n=calls.length
  const html=await render(Quiz,props,async state=>{
    state.value.value='处理'
    await Promise.all([state.submit(),state.submit()])
    assert.equal(state.correct.value,1)
  })
  assert.equal(calls.length,n+1)
  assert.match(html,/答对了/)
  assert.match(html,/宾语是问题/)
})
test('勾选资料后只使用选定范围，失效选择保持为空',async()=>{
  const n=calls.length
  const first=await render(Reading,{},async state=>{
    await state.load()
    assert.equal(state.scopeDocs.value.length,2)
    state.input.value='比较主旨'
    await state.search()
  },'/reading?mode=compare&docs=7,8')
  assert.equal(calls.length,n+1)
  assert.equal(calls[n].scope,'selected')
  assert.deepEqual([...calls[n].document_ids],[7,8])
  assert.match(first,/无结果/)
  const empty=await render(Reading,{},async state=>{
    await state.load()
    assert.equal(state.canSearch.value,false)
    await state.search()
  },'/reading?mode=compare&docs=9')
  assert.match(empty,/原先选择的资料已不可用/)
  assert.equal(calls.length,n+1)
})
test('查阅拆解时隐藏并保留原练习，返回后使用同一组题',async()=>{
  async function drill(state) {
    await state.load()
    await state.inspect(row,'practice')
    const quizPage=state.page.value
    await state.inspect(row,'syntax')
    assert.notEqual(state.page.value.id,quizPage.id)
    assert.equal(state.pages.value[0],quizPage)
    return quizPage
  }
  const nested=await render(Reading,{},drill)
  assert.match(nested,/Cities ____ extreme heat/)
  assert.match(nested,/aria-label="换篇练习"[^>]*display:\s*none/)
  const restored=await render(Reading,{},async state=>{
    const quizPage=await drill(state)
    state.back()
    assert.equal(state.page.value,quizPage)
  })
  assert.match(restored,/Cities ____ extreme heat/)
  assert.doesNotMatch(restored,/aria-label="换篇练习"[^>]*display:\s*none/)
})
test('词频按资料列出，义项只统计已分析位置',async()=>{
  const html=await render(Reading,{},async state=>{
    await state.load()
    state.pages.value=[{
      id:1,request:{action:'word',word:'address'},
      result:{action:'word',word:'address',sources:[row],steps:[],offset:0,more:false,total:3,analyzed:1,
        frequencies:[{document_id:7,filename:'City.txt',count:2,words:80},{document_id:8,filename:'Trees.txt',count:1,words:20}],
        senses:[{sense:'处理',count:1}]}
    }]
    state.sortRate.value=true
    assert.equal(state.frequencies.value[0].filename,'Trees.txt')
  })
  assert.match(html,/2 份资料 · 3 次/)
  assert.match(html,/已辨析 1 \/ 3/)
  assert.match(html,/处理 · 1 次/)
  assert.match(html,/50\.00/)
})
