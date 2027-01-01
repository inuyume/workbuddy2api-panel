import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ExternalLink, UserPlus } from 'lucide-react'
import { Button, buttonVariants } from '@/components/ui/button'
import { Dialog,DialogContent,DialogDescription,DialogHeader,DialogTitle,DialogTrigger } from '@/components/ui/dialog'
import { Field,FieldGroup,FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Tabs,TabsContent,TabsList,TabsTrigger } from '@/components/ui/tabs'
import { Choice,Problem } from '@/components/common'
import { copyText,get,post,refreshAccounts } from '@/lib/api'
import type {Identity} from '@/lib/types'

type Login={state:string;url:string}
type ImportResult={imported:number;skipped:number;errors?:string[]}

function Authorization({login,reset}:{login:Login;reset:()=>void}) {
  const query=useQuery({
    queryKey:['login',login.state],gcTime:0,refetchOnReconnect:false,
    queryFn:async({signal})=>{
      const result=await get<Identity & {done:boolean}>(`login/poll?state=${encodeURIComponent(login.state)}`,signal)
      if(result.done) refreshAccounts()
      return result
    },
    refetchInterval:q=>q.state.error||q.state.data?.done?false:3000,
  })
  if(query.error) return <Problem title="授权失败" error={query.error} retry={reset}/>
  if(query.data?.done) return <p role="status">已添加 {query.data.nickname||query.data.uid}，账号已载入。</p>
  return <div className="grid gap-3">
    <p className="note" role="status">在浏览器中完成登录，授权后这里会自动更新。</p>
    <code className="rounded bg-muted p-2 select-all">{login.url}</code>
    <div className="toolbar"><a className={buttonVariants()} href={login.url} target="_blank" rel="noopener noreferrer">打开授权页<ExternalLink aria-hidden data-icon="inline-end"/></a>
      <Button variant="outline" onClick={()=>copyText(login.url)}>复制链接</Button><Button variant="ghost" onClick={reset}>重新获取</Button>
    </div>
  </div>
}

function LoginForm({initialRealm='cn'}:{initialRealm?:string}){
  const [realm,setRealm]=useState(initialRealm)
  const start=useMutation({mutationFn:async()=>{
    const login=await post<Login>('login/start',{realm})
    if(!login.state || new URL(login.url).protocol!=='https:') throw new Error('授权链接无效，请重新获取。')
    return login
  }})
  return start.data?<Authorization login={start.data} reset={start.reset}/>:<FieldGroup>
    <Field><FieldLabel htmlFor="edition">账号版本</FieldLabel><Choice id="edition" label="账号版本" items={{cn:'国内版（CN）',global:'国际版（Global）'}} value={realm} onChange={setRealm}/></Field>
    {start.error && <Problem error={start.error} title="无法获取授权链接"/>}
    <Button onClick={()=>start.mutate()} disabled={start.isPending}>{start.isPending?'正在获取…':'获取授权链接'}</Button>
  </FieldGroup>
}

function ImportForm(){
  const upload=useMutation({mutationFn:(data:FormData)=>post<ImportResult>('import/cockpit',data),onSuccess:refreshAccounts})
  return <form onSubmit={event=>{event.preventDefault();upload.mutate(new FormData(event.currentTarget))}}><FieldGroup>
    <Field><FieldLabel htmlFor="json-file">Cockpit 导出的 JSON 文件</FieldLabel><Input id="json-file" type="file" name="file" accept=".json,application/json" required/></Field>
    <Button type="submit" disabled={upload.isPending}>{upload.isPending?'导入中…':'导入账号'}</Button>
    {upload.data && <div role="status">已导入 {upload.data.imported} 个，跳过 {upload.data.skipped} 个。{upload.data.errors?.map((msg,i)=><p className="note" key={i}>{msg}</p>)}</div>}
    {upload.error && <Problem title="导入失败" error={upload.error}/>}
  </FieldGroup></form>
}

export function AddAccount({relogin}:{relogin?:Identity}){
  const label=relogin?'重新登录':'添加账号'
  return <Dialog><DialogTrigger render={<Button size={relogin?'sm':'default'}/>}><UserPlus data-icon="inline-start" aria-hidden/>{label}</DialogTrigger>
    <DialogContent><DialogHeader><DialogTitle>{label}</DialogTitle><DialogDescription>{relogin?`请使用 ${relogin.nickname||relogin.uid.slice(0,8)} 对应的账号授权，完成后自动恢复选号。`:'添加完成后，账号池会自动更新。'}</DialogDescription></DialogHeader>
      <Tabs defaultValue="login" className="gap-5"><TabsList><TabsTrigger value="login">浏览器登录</TabsTrigger><TabsTrigger value="import">导入 JSON</TabsTrigger></TabsList>
        <TabsContent value="login"><LoginForm initialRealm={relogin?.realm}/></TabsContent><TabsContent value="import"><ImportForm/></TabsContent>
      </Tabs>
    </DialogContent>
  </Dialog>
}
