type Kind = 'ncm' | 'mflac' | 'mgg'
type Song = { Path:string; Name:string; Kind:Kind }
type Status = 'waiting' | 'running' | 'done' | 'failed'
type Task = Song & {tint:number; state:Status; result:string; error:string; row:HTMLElement}
interface Window {
  go: {main:{App:{
    Import(paths:string[]):Promise<{Files:Song[]; Skipped:number; Issues:string[]}>
    PickFiles():Promise<string[] | null>
    PickFolder(output:boolean):Promise<string>
    Convert(path:string, output:string):Promise<string>
    OpenFolder(path:string):Promise<void>
  }}}
  runtime:{
    WindowMinimise():void
    WindowToggleMaximise():void
    Quit():void
    OnFileDrop(callback:(x:number,y:number,paths:string[])=>void,useTarget:boolean):void
    EventsOn(name:string,callback:()=>void):void
  }
}
const el = (id:string) => document.getElementById(id)!
const button = (id:string) => el(id) as HTMLButtonElement
const rows = el('rows')
const tasks = new Map<string,Task>()
const labels = {waiting:'等待中', running:'转换中',done:'已完成',failed:'转换失败'}
const bridge = window.go.main.App
const desktop = window.runtime
let busy=false, scanning=false, stopRequested=false, batchHasQQ=false, timer=0
let dest=localStorage.getItem('output') || ''
const main=document.querySelector('main')!
const root=document.documentElement
const manual=el('manual') as HTMLDialogElement
const dots=(value:number)=>String(value).padStart(2,'0')
const source=(t:Task)=>t.Kind==='ncm'?'网易云音乐':'QQ 音乐'
const output=(t:Task)=>t.result?t.result.split('.').pop()!.toUpperCase():{ncm:'MP3 / FLAC',mflac:'FLAC',mgg:'OGG'}[t.Kind]

function setTheme(theme:'vinyl'|'tape'){
  root.dataset.theme=theme
  for(const name of ['vinyl','tape']){
    button(name+'Mode').setAttribute('aria-pressed',String(theme===name))
  }
  menu(false)
  localStorage.setItem('theme',theme)
  const current=rows.querySelector('.running')
  if(current)current.scrollIntoView({block:'nearest'})
}
button('vinylMode').onclick=()=>setTheme('vinyl')
button('tapeMode').onclick=()=>setTheme('tape')


function toast(text:string){
  clearTimeout(timer)
  el('toast').textContent=text
  el('toast').hidden=false
  timer=window.setTimeout(()=>el('toast').hidden=true,4200)
}

function icon(name:string){
  const ns='http://www.w3.org/2000/svg'
  const svg=document.createElementNS(ns,'svg')
  const use=document.createElementNS(ns,'use')
  use.setAttribute('href','#'+name)
  svg.append(use)
  return svg
}

function action(name:string,label:string,callback:()=>void) {
  const b=document.createElement('button')
  b.className='icon'
  b.title=label
  b.setAttribute('aria-label',label)
  b.append(icon(name))
  b.onclick=callback
  return b
}

function paint(t:Task) {
  const row=t.row
  row.className='row grid '+t.Kind+' '+t.state
  row.innerHTML='<span class="number"></span><div class="file"><img src="cover.svg" alt="" draggable="false"><div><b></b><small></small></div></div><span class="source"></span><span class="format"></span><span class="state"></span><div class="ops"></div>'
  const cell=(s:string)=>row.querySelector<HTMLElement>(s)!
  cell('img').style.filter='hue-rotate('+t.tint+'deg)'
  cell('b').textContent=t.Name
  cell('small').textContent=source(t)
  cell('.file').title=t.Path
  cell('.source').textContent=source(t)
  cell('.format').textContent=output(t)
  cell('.state').textContent=labels[t.state]
  if(t.state==='running')cell('.number').append(icon('levels'))
  else cell('.state').prepend(icon(t.state==='waiting'?'clock':t.state))
  if(t.error){
    const reason=document.createElement('div')
    reason.className='reason'
    reason.textContent=t.error
    row.append(reason)
  }
  if(t.state==='done'){
    cell('.ops').append(action('folder','打开输出文件夹',()=>bridge.OpenFolder(t.result).catch(e=>toast(String(e)))))
    cell('.state').title=t.result
  }
  if(t.state==='failed')cell('.ops').append(action('retry','重试此项',()=>run([t])))
  cell('.ops').append(action('x','从列表移除',()=>{
    if(busy||scanning)return
    tasks.delete(t.Path.toLowerCase())
    row.remove()
    refresh()
  }))
}

// 两种布局共用任务和进度，只切换外观。
function describe(t:Task|undefined,phase:string){
  el('phase').textContent=phase
  el('phaseIcon').setAttribute('href',busy?'#levels':'#note')
  const title=t?t.Name.slice(0,-t.Kind.length-1):'音乐格式转换'
  el('track').textContent=title
  el('track').title=t?.Path||''
  el('details').textContent=t?source(t)+'　·　'+t.Kind.toUpperCase()+' → '+output(t):'网易云音乐　/　QQ 音乐'
  el('sleeve').style.filter='hue-rotate('+(t?.tint??0)+'deg)'
}

function progress(processed:number,total:number){
  const percent=total?Math.floor(100*processed/total):0
  el('caption').textContent=total?'已处理 '+processed+' / '+total:'等待添加文件'
  el('processed').textContent=dots(processed)
  el('total').textContent=' / '+dots(total)
  el('percent').textContent=percent+'%'
  el('progress').setAttribute('aria-valuenow',String(percent))
  el('progress').style.setProperty('--progress',percent+'%')
  const bars=el('wave').children
  for(let i=0;i<bars.length;i++)bars[i].classList.toggle('lit',i<bars.length*percent/100)
}

function refresh(){
  const all=[...tasks.values()]
  const done=all.filter(t=>t.state==='done').length
  const fail=all.filter(t=>t.state==='failed').length
  const waiting=all.length-done-fail
  const locked=busy||scanning
  main.classList.toggle('blank',!all.length)
  main.classList.toggle('working',busy)
  el('count').textContent=String(all.length)
  el('hintIcon').setAttribute('href',locked||fail?'#help':'#upload')
  el('hint').querySelector('span')!.textContent=scanning?'正在读取文件…':
    busy?(batchHasQQ?'转换期间，请保持 QQ 音乐运行':'完成当前文件后可停止'):
    fail?done+' 项完成，'+fail+' 项失败':'可继续拖入文件或文件夹'
  if(!busy){
    progress(done+fail,all.length)
    const item=all.find(t=>t.state==='waiting')||all.find(t=>t.state==='failed')||all.at(-1)
    describe(item,scanning?'正在读取文件…':waiting?'等待转换':fail?fail+' 项失败':done?'全部完成':'本地音乐')
  }
  for(const id of ['files','folders','destination'])button(id).disabled=locked
  button('clear').disabled=locked||!all.length
  button('start').disabled=scanning||stopRequested||(!busy&&done===all.length)
  const label=busy?(stopRequested?'完成当前项后停止':'停止转换'):waiting?'开始转换':fail?'重试失败项':all.length?'转换完成':'开始转换'
  button('start').replaceChildren(icon(busy?'stop':fail&&!waiting?'retry':all.length&&done===all.length?'tick':'play'),label)
  rows.inert=locked
}

async function add(paths:string[]|null) {
  if(!paths?.length)return
  if(busy||scanning){toast('请等当前任务结束后再添加');return}
  if(manual.open)return
  scanning=true
  menu(false)
  refresh()
  try{
    const scan=await bridge.Import(paths)
    const fragment=document.createDocumentFragment()
    let count=0,skip=scan.Skipped
    for(const song of scan.Files){
      const key=song.Path.toLowerCase()
      if(tasks.has(key)){skip++;continue}
      const tint=[0,116,-76,65,-118,28][tasks.size%6]
      const task:Task={...song,tint,state:'waiting',error:'',result:'',row:document.createElement('div')}
      tasks.set(key,task)
      paint(task)
      fragment.append(task.row)
      count++
    }
    rows.append(fragment)
    if(scan.Issues.length||skip){
      const msg=['已添加 '+count+' 个文件']
      if(skip)msg.push('跳过 '+skip+' 个重复或不支持的文件')
      if(scan.Issues.length)msg.push(scan.Issues.length+' 项读取失败，'+scan.Issues[0])
      toast(msg.join('，'))
    }else if(!count)toast('没有找到 NCM、MFLAC 或 MGG 文件')
  }catch(e){toast('导入失败：'+String(e))}
  finally{scanning=false;refresh()}
}

async function run(batch:Task[]) {
  if(busy||scanning||!batch.length)return
  busy=true
  batchHasQQ=batch.some(t=>t.Kind!=='ncm')
  // 继续和重试时仍按全队列计数，保留本批以外已经处理过的文件。
  const finished=[...tasks.values()].filter(t=>t.state==='done'||t.state==='failed').length
  const before=finished-batch.filter(t=>t.state==='failed').length
  let completed=0
  menu(false)
  el('toast').hidden=true
  refresh()
  try{
    for(const t of batch){
      if(stopRequested)break
      t.state='running'
      t.error=''
      paint(t)
      describe(t,'正在转换')
      progress(before+completed,tasks.size)
      t.row.scrollIntoView({block:'nearest'})
      try{
        t.result=await bridge.Convert(t.Path,dest)
        t.state='done'
      }catch(e){
        t.error=String(e)
        t.state='failed'
      }
      completed++
      paint(t)
    }
    if(stopRequested&&completed<batch.length)toast('已停止，剩余文件仍在队列中')
  }finally{
    busy=false
    stopRequested=false
    refresh()
  }
}

function menu(open:boolean) {
  el('menu').hidden=!open
  button('destination').setAttribute('aria-expanded',String(open))
}
function choose(path:string) {
  dest=path
  localStorage.setItem('output',path)
  el('where').textContent=path||'源文件所在文件夹'
  el('where').title=el('where').textContent
  menu(false)
}
button('files').onclick=()=>bridge.PickFiles().then(add).catch(e=>toast(String(e)))
button('folders').onclick=()=>bridge.PickFolder(false).then(path=>{if(path)return add([path])}).catch(e=>toast(String(e)))
button('clear').onclick=()=>{tasks.clear();rows.replaceChildren();el('toast').hidden=true;refresh()}
button('start').onclick=()=>{
  if(busy){stopRequested=true;refresh();return}
  const all=[...tasks.values()]
  const waiting=all.filter(t=>t.state==='waiting')
  run(waiting.length?waiting:all.filter(t=>t.state==='failed'))
}
button('destination').onclick=()=>menu(el('menu').hidden)
button('original').onclick=()=>choose('')
button('custom').onclick=()=>{
  menu(false)
  bridge.PickFolder(true).then(path=>{if(path)choose(path)}).catch(e=>toast(String(e)))
}
document.addEventListener('click',e=>{if(!(e.target as Element).closest('.destination'))menu(false)})
document.addEventListener('keydown',e=>{if(e.key==='Escape')menu(false)})
button('guide').onclick=()=>manual.showModal()
button('dismiss').onclick=()=>manual.close()
button('min').onclick=()=>desktop.WindowMinimise()
button('max').onclick=()=>desktop.WindowToggleMaximise()
button('close').onclick=()=>{if(busy)toast('请先停止转换，等待当前文件完成');else desktop.Quit()}
desktop.EventsOn('busy',()=>toast('请等待当前文件完成后关闭'))
desktop.OnFileDrop((_x,_y,paths)=>add(paths),false)
window.addEventListener('dragover',e=>{if(!busy&&!scanning&&!manual.open&&e.dataTransfer?.types.includes('Files'))document.body.classList.add('dragging')})
window.addEventListener('dragleave',e=>{if(!e.relatedTarget)document.body.classList.remove('dragging')})
for(const event of ['drop','dragend','blur'])window.addEventListener(event,()=>document.body.classList.remove('dragging'))
// 装饰波形仅表示已处理的文件比例，不读取音频样本。
for(let i=0;i<70;i++){
  const bar=document.createElement('i')
  const height=3+Math.abs(Math.sin(i*.32)+.8*Math.cos(i*.21))*(21+11*Math.sin(i*7))
  bar.style.height=Math.round(height*1.55)+'%'
  el('wave').append(bar)
}
setTheme(root.dataset.theme==='tape'?'tape':'vinyl')
choose(dest)
refresh()
