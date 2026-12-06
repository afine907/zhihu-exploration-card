import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'

const output = path.resolve(process.argv[2] ?? 'test-artifacts/dealer')
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH ?? 'C:/Program Files/Google/Chrome/Application/chrome.exe'})
const baseURL = process.env.PREVIEW_URL ?? 'http://127.0.0.1:8789'
const record = process.env.PREVIEW_SKIP_VIDEO !== '1'
const checks = []
async function setup(name, viewport, options = {}) {
 const context = await browser.newContext({baseURL,viewport,...options})
 await context.request.post('/api/v1/auth/guest',{data:{deviceId:`dealer-${name}-${Date.now()}`}})
 const page=await context.newPage()
 const errors=[];page.on('pageerror',e=>errors.push(e.message))
 await page.goto('/today');await page.getByTestId('card-back').waitFor();await page.evaluate(()=>document.fonts.ready)
 return {context,page,errors}
}
async function data(context,path){const response=await context.request.get(path);assert.equal(response.status(),200);return (await response.json()).data}
async function drawRequest(context,key){return context.request.post('/api/v1/today/draw',{data:{},headers:{'Idempotency-Key':key}})}
async function sample(page){
 await page.evaluate(()=>{
  const start = performance.now()
  const card = document.querySelector('.card-scene')
  const originalY = card.getBoundingClientRect().y
  const motion = window.__drawMotion = { originalY, minY: originalY, flipped: false, fanned: false, frontAtBurst: 0, plannedTurns: 0, maskedTurns: 0, dropDistance: 0 }
  let maskFacing = false
  let initialDropY
  function frame(now) {
   const front = card.querySelector('.card-3d')
   motion.minY = Math.min(motion.minY, card.getBoundingClientRect().y)
   motion.flipped ||= front.classList.contains('is-drawing')
   motion.fanned ||= Boolean(document.querySelector('.deck-is-fanning'))
   const matrix = new DOMMatrixReadOnly(getComputedStyle(front).transform)
   const mask = front.querySelector('.card-spin-cover')
   if (!motion.plannedTurns && mask) {
    const keyframes = front.getAnimations().find(a => a.animationName === 'cardDrawFlip')?.effect?.getKeyframes()
    if (keyframes?.length > 2) {
     const angle = frame => Number(frame.transform.match(/rotateY\((\d+)deg\)/)?.[1])
     motion.plannedTurns = (angle(keyframes[keyframes.length - 1]) - angle(keyframes[0])) / 360
    }
   }
   if (front.classList.contains('is-drawing')) motion.flipStart ??= now
   const maskOpacity = mask && getComputedStyle(mask).opacity
   const nowFacing = maskOpacity === '1' && matrix.m11 > 0
   if (nowFacing && !maskFacing) motion.maskedTurns++
   maskFacing = nowFacing
   if (maskOpacity === '0' && matrix.m11 > 0) motion.frontAt ??= now
   const dust = document.querySelector('[data-testid="stardust-celebration"]')
   if (dust && !motion.frontAtBurst) {
    motion.frontAtBurst = matrix.m11
    motion.burstAt = now
   }
   const dropping = document.querySelector('.deck-is-dropping')
   if (dropping) {
    motion.dropAt ??= now
    const y = dropping.getBoundingClientRect().top
    initialDropY ??= y
    motion.dropDistance = Math.max(motion.dropDistance, y - initialDropY)
   }
   if (performance.now() - start < 2600) requestAnimationFrame(frame)
  }
  requestAnimationFrame(frame)
 })
}
function assertReveal(motion, label) {
 assert.ok(motion.flipped && !motion.fanned, `${label}: only the selected card flips`)
 assert.equal(motion.plannedTurns,3.5,`${label}: card turns 3.5 times with its cover hidden`)
 assert.ok(motion.maskedTurns >= 1,`${label}: the spinning card shows its back during the fast phase`)
 assert.ok(motion.frontAt - motion.flipStart > 380, `${label}: front only appears after the fast half (ease-out)`)
 assert.ok(motion.originalY - motion.minY < 24, `${label}: front card flips in place`)
 assert.ok(motion.frontAtBurst > 0, `${label}: stardust starts as the front comes into view`)
 assert.ok(motion.burstAt >= motion.frontAt && motion.burstAt - motion.frontAt <= 50, `${label}: reveal has no additional beat`)
 assert.equal(motion.dropAt, undefined, `${label}: opening the card and drawing are independent`)
}
try {
 for(const [name,viewport] of [['desktop',{width:1440,height:1024}],['mobile',{width:390,height:844}]]){
  const {context,page,errors}=await setup(name,viewport,record ? {recordVideo:{dir:'test-artifacts/dealer-video',size:viewport}} : {})
  let drawPosts=0;page.on('request',r=>{if(r.method()==='POST'&&r.url().endsWith('/today/draw'))drawPosts++})
  await page.screenshot({path:path.join(output,`${name}-01-ready.png`)})
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,0)
  await page.waitForTimeout(500);await sample(page)
  await page.getByRole('button',{name:'抽今日卡',exact:true}).evaluate(b=>{b.click();b.click()})
  await page.getByTestId('stardust-celebration').waitFor()
  await page.waitForTimeout(320);await page.screenshot({path:path.join(output,`${name}-03-stardust.png`)})
  await page.waitForFunction(() => {
   const canvas = document.querySelector('.stardust-canvas')
   if (!canvas) return false
   const rgba = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data
   let brightPixels = 0
   for (let i = 3; i < rgba.length; i += 4) if (rgba[i] > 100 && ++brightPixels > 300) return true
   return false
  }, undefined, { polling: 100, timeout: 1800 })
  await page.getByRole('button',{name:/再抽一张/}).waitFor();await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  await page.screenshot({path:path.join(output,`${name}-04-revealed.png`)})
  assertReveal(await page.evaluate(()=>window.__drawMotion),name)
  assert.equal(drawPosts,1,'double click sends one draw')
  assert.equal((await data(context,'/api/v1/today')).drawnCount,1)
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,0,'drawing alone cannot create history')
  assert.equal(await page.locator('.trajectory-hint').count(),0,'drawing must not show reading guidance')
  await page.locator('.deck-layer-left').waitFor()
  await page.getByTestId('card-face').getByRole('button',{name:/轻触展开阅读/}).click()
  await page.locator('.deck-is-dropping').first().waitFor({state:'attached'})
  await page.locator('#story-title').waitFor();await page.getByRole('dialog',{name:'轨迹提示',exact:true}).waitFor()
  await page.locator('.deck-layer-left').waitFor({state:'detached'})
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,1,'opening reading immediately saves history')
  await page.waitForTimeout(450);await page.screenshot({path:path.join(output,`${name}-05-reading-hint.png`)})
  const bubble=await page.locator('.trajectory-hint').boundingBox()
  const link=await page.getByTestId('reading-overlay').locator('[data-trajectory-link]:visible').boundingBox()
  assert.ok(bubble.x>=0&&bubble.x+bubble.width<=viewport.width+1)
  assert.ok(viewport.width<1024?bubble.y+bubble.height<link.y:bubble.x>link.x+link.width,'bubble points to visible trail navigation')
  await page.getByRole('dialog',{name:'轨迹提示',exact:true}).waitFor({state:'detached',timeout:5800})
  const scroller=page.locator('[data-reading-scroll]')
  await scroller.evaluate(e=>e.scrollTop=document.querySelector('#story-start').offsetTop)
  await page.waitForTimeout(400)
  if(viewport.width<1024 && await page.locator('.editorial-comic-track').count()){
   const track=page.locator('.editorial-comic-track');await track.evaluate(e=>e.scrollTo({left:e.clientWidth,behavior:'instant'}));await page.waitForTimeout(350)
  }
  await page.screenshot({path:path.join(output,`${name}-06-story.png`)})
  await page.getByRole('button',{name:'收起返回今日探索卡'}).click();await page.getByTestId('reading-overlay').waitFor({state:'detached'})
  await sample(page);await page.getByRole('button',{name:/再抽一张/}).click()
  await page.getByTestId('stardust-celebration').waitFor()
  await page.screenshot({path:path.join(output,`${name}-07-second-reveal.png`)})
  await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,1,'redraw leaves history unchanged')
  assert.equal(await page.getByTestId('card-flight').count(),0,'there is no flight to trail')
  await page.getByTestId('card-face').getByRole('button',{name:/轻触展开阅读/}).click()
  await page.getByRole('checkbox',{name:'下次不再出现'}).check()
  await page.getByRole('button',{name:'我知道了',exact:true}).click()
  assert.equal(await page.evaluate(()=>localStorage.getItem('exploration.hide-trail-hint')),'1')
  await page.getByTestId('reading-overlay').locator('[data-trajectory-link]:visible').click()
  await page.getByTestId('reading-overlay').waitFor({state:'detached'})
  await page.locator('.trajectory-card').first().waitFor()
  assert.equal(await page.locator('.trajectory-card').count(),2)
  await page.screenshot({path:path.join(output,`${name}-08-history.png`)})
  await page.locator('.trajectory-card a').first().click();await page.locator('#story-title').waitFor()
  assert.equal(await page.locator('.trajectory-hint').count(),0,'do not show preference persists')
  await page.waitForTimeout(450)
  assert.deepEqual(errors,[])
  const video=page.video();await context.close();await video?.saveAs(path.join(output,`${name}-dealer-preview.webm`))
  checks.push(`${name}: 叠牌原地翻面，星尘在卡面翻正后出现；阅读才保存，5 秒气泡与不再提示，历史无重复。`)
 }
 // 小屏、中英文、减弱动态、到十张停止及刷新后的服务端状态。
 for(const width of [320,375]){
  const {context,page,errors}=await setup(`small-${width}`,{width,height:812},{reducedMotion:'reduce'})
  await page.getByRole('button',{name:'抽今日卡',exact:true}).click();await page.getByTestId('card-face').waitFor()
  assert.equal(await page.getByTestId('stardust-celebration').count(),0)
  await page.getByRole('button',{name:'Switch to English'}).click()
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1),false)
  for(let i=1;i<10;i++){assert.equal((await drawRequest(context,`quota-${width}-${i}`)).status(),200)}
  const over=await drawRequest(context,'over');assert.equal(over.status(),409);assert.equal((await over.json()).code,40905)
  await page.reload();await page.getByRole('button',{name:'All 10 cards drawn. See you tomorrow!'}).waitFor()
  assert.ok(await page.getByRole('button',{name:'All 10 cards drawn. See you tomorrow!'}).isDisabled())
  await page.getByTestId('card-face').getByRole('button',{name:/Tap to read/}).click();await page.locator('#story-title').waitFor()
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1),false)
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,1)
  assert.deepEqual(errors,[]);await context.close()
  checks.push(`${width}px: 英文界面与正文无横向溢出，减弱动态时静态揭晓，十张后接口拒绝、刷新保持、最后一张仍可阅读。`)
 }
 // 慢响应也不能让浏览器提前翻出占位卡。
 {
  const {context,page,errors}=await setup('slow-response',{width:390,height:844})
  await page.route('**/api/v1/today/draw',async route=>{
   const response=await route.fetch()
   await new Promise(resolve=>setTimeout(resolve,1150))
   await route.fulfill({response})
  })
  await sample(page)
  await page.getByRole('button',{name:'抽今日卡',exact:true}).click()
  await page.waitForTimeout(400)
  assert.equal(await page.locator('.card-3d.is-flipped').count(),1)
  assert.equal(await page.getByTestId('stardust-celebration').count(),0)
  await page.getByTestId('stardust-celebration').waitFor()
  await page.getByTestId('card-face').getByRole('button',{name:/轻触展开阅读/}).waitFor()
  await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assertReveal(await page.evaluate(()=>window.__drawMotion),'slow response')
  assert.deepEqual(errors,[])
  await context.close()
  checks.push('接口延迟时保留卡背，内容就位后完整翻面并直接揭晓星尘。')
 }
 // 连抽慢响应时，旧卡留在正面，等新卡准备好后再退出。
 {
  const {context,page,errors}=await setup('slow-repeat',{width:390,height:844},{hasTouch:true})
  const draw=page.locator('.draw-glass-button')
  const card=page.getByTestId('card-face')
  await draw.click()
  await card.waitFor()
  await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  const first=await card.locator('.editorial-face-number').innerText()
  let release
  const pendingResponse=new Promise(resolve=>{release=resolve})
  await page.route('**/api/v1/today/draw',async route=>{
   await pendingResponse
   await route.continue()
  },{times:1})
  try {
   await Promise.all([
    page.waitForRequest(request=>request.method()==='POST'&&request.url().endsWith('/today/draw')),
    draw.click(),
   ])
   await page.locator('.draw-glass-button[aria-busy="true"]').waitFor()
   assert.equal(await card.locator('.editorial-face-number').innerText(),first)
   assert.equal(await page.locator('.card-3d.is-flipped,.card-3d.is-drawing,.deck-is-dropping').count(),0)
  } finally { release() }
  await page.locator('.card-repeat-outgoing').waitFor({state:'attached'})
  assert.equal(await page.locator('.card-repeat-outgoing .editorial-face-number').innerText(),first)
  await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assert.notEqual(await card.locator('.editorial-face-number').innerText(),first)
  assert.equal(await page.locator('.card-repeat-outgoing').count(),0)
  assert.deepEqual(errors,[])
  await context.close()
  checks.push('手机连抽慢响应时旧卡留在正面，新卡就位后旧卡才退出。')
 }
 // 服务端已发牌但响应丢失时，重试必须复用 key；不得多消耗额度。
 {
  const {context,page}=await setup('retry',{width:390,height:844})
  const keys=[];let first=true
  await page.route('**/api/v1/today/draw',async route=>{
   keys.push(route.request().headers()['idempotency-key'])
   if(first){first=false;await route.fetch();await route.abort()}else await route.continue()
  })
  await page.getByRole('button',{name:'抽今日卡',exact:true}).click()
  await page.getByRole('button',{name:'重试抽卡',exact:true}).waitFor()
  assert.equal(await page.getByTestId('stardust-celebration').count(),0)
  await page.getByRole('button',{name:'重试抽卡',exact:true}).click();await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assert.equal(keys[0],keys[1]);assert.equal((await data(context,'/api/v1/today')).drawnCount,1)
  await context.close();checks.push('响应丢失后重试复用幂等键，额度只扣一次，失败时没有揭晓星尘。')
 }
 await fs.writeFile(path.join(output,'verification.json'),JSON.stringify({baseURL,checks},null,2))
 console.log(JSON.stringify(checks,null,2))
}finally{await browser.close()}
