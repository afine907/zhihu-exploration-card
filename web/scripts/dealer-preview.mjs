import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import path from 'node:path'

const output = path.resolve(process.argv[2] ?? 'test-artifacts/dealer')
await fs.mkdir(output, { recursive: true })
const browser = await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH ?? 'C:/Program Files/Google/Chrome/Application/chrome.exe'})
const baseURL = process.env.PREVIEW_URL ?? 'http://127.0.0.1:8789'
const checks = []
async function setup(name, viewport, options = {}) {
 const context = await browser.newContext({baseURL,viewport,...options})
 await context.request.post('/api/v1/auth/guest',{data:{deviceId:`dealer-${name}-${Date.now()}`}})
 const page=await context.newPage()
 const errors=[];page.on('pageerror',e=>errors.push(e.message))
 await page.goto('/today');await page.getByTestId('dealer-machine').waitFor();await page.evaluate(()=>document.fonts.ready)
 return {context,page,errors}
}
async function data(context,path){const response=await context.request.get(path);assert.equal(response.status(),200);return (await response.json()).data}
async function drawRequest(context,key){return context.request.post('/api/v1/today/draw',{data:{},headers:{'Idempotency-Key':key}})}
async function sample(page){
 await page.evaluate(()=>{
  window.__dealFrames=[];window.__stages=[];const start=performance.now()
  function frame(){window.__stages.push(document.querySelector('[data-testid="draw-fx"]')?.dataset.stage);const e=document.querySelector('[data-testid="dealing-card"]');if(e){const r=e.getBoundingClientRect();window.__dealFrames.push({x:r.x+r.width/2,y:r.y+r.height/2,w:r.width,transform:getComputedStyle(e).transform})}if(performance.now()-start<3600)requestAnimationFrame(frame)}
  requestAnimationFrame(frame)
 })
}
function assertFlight(frames, label){
 assert.ok(frames.length>12,`${label}: animation produces continuous frames`)
 const min=Math.min(...frames.map(f=>f.y)), first=frames[0],last=frames.at(-1)
 assert.ok(first.y-min>100,`${label}: card launches upwards from machine`)
 assert.ok(last.y-min>80,`${label}: card falls back towards centre`)
 assert.ok(Math.max(...frames.map(f=>f.x))-Math.min(...frames.map(f=>f.x))<1,`${label}: launch and landing stay on the vertical centre line`)
 assert.ok(last.w>first.w*2,`${label}: card grows on landing`)
}
try {
 for(const [name,viewport] of [['desktop',{width:1440,height:1024}],['mobile',{width:390,height:844}]]){
  const {context,page,errors}=await setup(name,viewport,{recordVideo:{dir:'test-artifacts/dealer-video',size:viewport}})
  let drawPosts=0;page.on('request',r=>{if(r.method()==='POST'&&r.url().endsWith('/today/draw'))drawPosts++})
  await page.screenshot({path:path.join(output,`${name}-01-ready.png`)})
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,0)
  await page.waitForTimeout(500);await sample(page)
  await page.getByRole('button',{name:'抽今日卡',exact:true}).evaluate(b=>{b.click();b.click()})
  await page.getByTestId('dealing-card').waitFor();await page.waitForTimeout(450)
  await page.screenshot({path:path.join(output,`${name}-02-launch.png`)})
  await page.waitForTimeout(700);await page.screenshot({path:path.join(output,`${name}-03-falling.png`)})
  await page.getByRole('button',{name:/再抽一张/}).waitFor();await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assert.ok(await page.evaluate(()=>window.__stages.includes('impact')),'celebration fires on landing')
  await page.screenshot({path:path.join(output,`${name}-04-revealed.png`)})
  assertFlight(await page.evaluate(()=>window.__dealFrames),name)
  assert.equal(drawPosts,1,'double click sends one draw')
  assert.equal((await data(context,'/api/v1/today')).drawnCount,1)
  assert.equal((await data(context,'/api/v1/trajectory')).timeline.length,0,'drawing alone cannot create history')
  assert.equal(await page.locator('.trajectory-hint').count(),0,'drawing must not show reading guidance')
  await page.getByTestId('card-face').getByRole('button',{name:/轻触展开阅读/}).click()
  await page.locator('#story-title').waitFor();await page.getByRole('dialog',{name:'轨迹提示',exact:true}).waitFor()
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
  if(viewport.width<1024){
   const track=page.locator('.editorial-comic-track');await track.evaluate(e=>e.scrollTo({left:e.clientWidth,behavior:'instant'}));await page.waitForTimeout(350)
  }
  await page.screenshot({path:path.join(output,`${name}-06-story.png`)})
  await page.getByRole('button',{name:'收起返回今日探索卡'}).click();await page.getByTestId('reading-overlay').waitFor({state:'detached'})
  await sample(page);await page.getByRole('button',{name:/再抽一张/}).click()
  await page.getByTestId('return-to-deck').waitFor();await page.waitForTimeout(160)
  await page.screenshot({path:path.join(output,`${name}-07-return-to-machine.png`)})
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
  const video=page.video();await context.close();await video.saveAs(path.join(output,`${name}-dealer-preview.webm`))
  checks.push(`${name}: 发卡机竖直发射/平稳下落/翻面礼花，重抽返回机器，不飞向轨迹；阅读才保存，5秒气泡与不再提示，历史无重复。`)
 }
 // 小屏、中英文、减弱动态、到十张停止及刷新后的服务端状态。
 for(const width of [320,375]){
  const {context,page,errors}=await setup(`small-${width}`,{width,height:812},{reducedMotion:'reduce'})
  await page.getByRole('button',{name:'抽今日卡',exact:true}).click();await page.getByTestId('card-face').waitFor()
  assert.equal(await page.getByTestId('dealing-card').count(),0)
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
  checks.push(`${width}px: 英文界面与正文无横向溢出，减弱动态不发射，十张后接口拒绝、刷新保持、最后一张仍可阅读。`)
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
  assert.equal(await page.getByTestId('dealing-card').count(),0)
  await page.getByRole('button',{name:'重试抽卡',exact:true}).click();await page.waitForFunction(()=>!document.querySelector('.draw-glass-button')?.disabled)
  assert.equal(keys[0],keys[1]);assert.equal((await data(context,'/api/v1/today')).drawnCount,1)
  await context.close();checks.push('响应丢失后重试复用幂等键，额度只扣一次，失败时清理发射卡。')
 }
 await fs.writeFile(path.join(output,'verification.json'),JSON.stringify({baseURL,checks},null,2))
 console.log(JSON.stringify(checks,null,2))
}finally{await browser.close()}
