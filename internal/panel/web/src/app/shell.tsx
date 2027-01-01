import { useEffect, useLayoutEffect, useState } from 'react'
import { Link, Outlet, useLocation } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { m } from 'motion/react'
import { Activity, Boxes, ChartColumn, Check, ClipboardList, Coins, KeyRound, Menu, Monitor, Moon, ScrollText, Settings2, Sun, UsersRound } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent,CardHeader,CardTitle,CardDescription } from '@/components/ui/card'
import { Field, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet'
import { Loading, Problem } from '@/components/common'
import { overviewQuery, unlock, useLocked } from '@/lib/api'
import { duration } from '@/lib/format'
import type { Overview } from '@/lib/types'
import { usePreferences } from '@/stores/preferences'
import mark from '@/mark.svg'

const pages = [
  { path:'/usage', title:'用量分析', icon:ChartColumn },
  { path:'/accounts', title:'账号池', icon:UsersRound },
  { path:'/packages', title:'积分构成', icon:Coins },
  { path:'/models', title:'模型与档位', icon:Boxes },
  { path:'/taskscenter', title:'任务中心', icon:ClipboardList },
  { path:'/logs', title:'运行日志', icon:ScrollText },
  { path:'/config', title:'系统配置', icon:Settings2 },
] as const
const themes = {auto: ['跟随系统', Monitor], light:['浅色', Sun], dark:['深色',Moon]} as const

function Brand() {
  return <div className="brand" translate="no"><img src={mark} alt="" width={32} height={32}/>WorkBuddy2API</div>
}

function ThemeMenu() {
  const theme=usePreferences(s=>s.theme),setTheme=usePreferences(s=>s.setTheme)
  const Icon=themes[theme][1]
  return <DropdownMenu><DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="切换主题"/>}><Icon aria-hidden/></DropdownMenuTrigger>
    <DropdownMenuContent align="end"><DropdownMenuGroup>{(Object.keys(themes) as (keyof typeof themes)[]).map(mode=>{
      const [label,ItemIcon]=themes[mode]
      return <DropdownMenuItem key={mode} onClick={()=>setTheme(mode)}><ItemIcon aria-hidden/>{label}{mode===theme && <Check aria-hidden className="ml-auto"/>}</DropdownMenuItem>
    })}</DropdownMenuGroup></DropdownMenuContent></DropdownMenu>
}

function Access() {
  const [error,setError]=useState(''),[busy,setBusy]=useState(false)
  return <main className="access"><Card className="w-full max-w-sm">
    <CardHeader><Brand/><CardTitle><h1 className="mt-6">访问控制台</h1></CardTitle><CardDescription>请输入网关配置中的访问密钥。</CardDescription></CardHeader>
    <CardContent><form onSubmit={async event=>{
      event.preventDefault()
      const value=String(new FormData(event.currentTarget).get('key') || '').trim()
      if(!value || busy) return
      setBusy(true); setError('')
      try {await unlock(value)} catch(e){setError((e as Error).message)} finally {setBusy(false)}
    }}><FieldGroup><Field data-invalid={!!error}><FieldLabel htmlFor="key">API 密钥</FieldLabel>
      <Input id="key" name="key" type="password" required autoComplete="current-password" spellCheck={false} aria-invalid={!!error} />
      {error && <FieldError>{error}</FieldError>}
    </Field><Button type="submit" size="lg" disabled={busy}>{busy?<Spinner data-icon="inline-start"/>:<KeyRound data-icon="inline-start" aria-hidden/>}进入控制台</Button></FieldGroup></form></CardContent>
  </Card></main>
}

function Navigation({overview,close}:{overview?:Overview; close?:()=>void}) {
  return <div className="nav-inner">
    <Brand/>
    <nav aria-label="主导航">{pages.map(({path,title,icon:Icon})=><Link key={path} to={path} onClick={close} activeOptions={{includeSearch:false}}>
      <Icon aria-hidden/>{title}
      {path==='/accounts' && overview && <span className="ml-auto text-xs tabular-nums">{overview.total}</span>}
    </Link>)}</nav>
    <div className="nav-status"><div className="flex items-center gap-2"><Activity aria-hidden className="size-4"/>网关状态</div>
      <div className="note">{overview ? `运行 ${duration(overview.uptime_sec)} ` : '连接中…'}</div>
      <div className="note">{overview?.redis_mode==='upstash'?'SQLite + Redis':'SQLite'} <span className="float-right">{overview?.version && `v${overview.version}`}</span></div>
    </div>
  </div>
}

export function Shell() {
  const path=useLocation({select:s=>s.pathname})
  const page=pages.find(p=>p.path===path) ?? pages[0]
  const [open,setOpen]=useState(false)
  const theme=usePreferences(s=>s.theme)
  const locked=useLocked()
  const overview=useQuery({...overviewQuery,enabled:!locked,refetchInterval:path==='/accounts'?5000:30000})
  const info=overview.data
  useLayoutEffect(()=>{
    const media=matchMedia('(prefers-color-scheme: dark)')
    const apply=()=>{
      const dark=theme==='dark'||(theme==='auto' && media.matches)
      document.documentElement.classList.toggle('dark',dark)
      document.querySelector('meta[name="theme-color"]')?.setAttribute('content',dark?'#0f172a':'#f6f8fa')
    }
    apply();media.addEventListener('change',apply)
    return ()=>media.removeEventListener('change',apply)
  },[theme])
  useEffect(()=>{document.title=`${page.title} · WorkBuddy2API`},[page])
  if(locked) return <Access/>
  return <div className="app-layout">
    <a href="#content" className="skip" onClick={event=>{event.preventDefault();document.getElementById('content')?.focus()}}>跳至主要内容</a>
    <aside className="sidebar"><Navigation overview={info}/></aside>
    <div className="min-w-0">
      <header className="topbar">
        <div className="lg:hidden"><Sheet open={open} onOpenChange={setOpen}>
          <SheetTrigger render={<Button size="icon" variant="ghost" aria-label="打开导航"/>}><Menu aria-hidden/></SheetTrigger>
          <SheetContent side="left"><SheetTitle className="sr-only">页面导航</SheetTitle><Navigation overview={info} close={()=>setOpen(false)}/></SheetContent>
        </Sheet></div>
        <h1>{page.title}</h1>
        <div className="ml-auto flex items-center gap-3">
          <Link to="/accounts" className="health" data-ok={!!info?.healthy && !overview.error}>
            <i aria-hidden/>{overview.error?'连接异常':!info?'连接中…':info.total?`${info.healthy} / ${info.total} 可用`:'添加账号'}
          </Link><ThemeMenu/>
        </div>
      </header>
      <main id="content" tabIndex={-1}>
        {overview.error && <Problem error={overview.error} retry={overview.refetch} title="网关连接失败"/>}
        {info ? <m.div key={path} className="page" initial={{opacity:0.65}} animate={{opacity:1}} transition={{duration:.16}}><Outlet/></m.div> : overview.isPending && <Loading/>}
      </main>
    </div>
  </div>
}
