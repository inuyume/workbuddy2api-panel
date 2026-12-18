import { useState } from 'react'
import { useBlocker } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm, useController, type Control } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { Eye, EyeOff, Save } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Field, FieldGroup, FieldLabel, FieldDescription, FieldError } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from '@/components/ui/input-group'
import { Switch } from '@/components/ui/switch'
import { Spinner } from '@/components/ui/spinner'
import { Choice, Confirm, Loading, Problem, Section } from '@/components/common'
import { changeKey, get, notify, post } from '@/lib/api'
import type {ConfigResponse} from '@/lib/types'
import {schema,groups,keyOf,changes,defaults,type Spec,type Values} from './schema'

function ConfigField({spec,control}:{spec:Spec;control:Control<Values>}) {
  const [visible,setVisible]=useState(false)
  const {field,fieldState:{error}}=useController({name:keyOf(spec),control})
  const label=<FieldLabel htmlFor={spec.path}>{spec.label} {spec.restart && <Badge variant="outline">需重启</Badge>}</FieldLabel>
  const props={...field,id:spec.path,value:String(field.value),autoComplete:'off',spellCheck:false,'aria-invalid':!!error,'aria-describedby':error?`${spec.path}-error`:undefined}
  if(spec.kind==='switch') return <Field orientation="horizontal" className="self-center">{label}
    <Switch name={field.name} ref={field.ref} id={spec.path} checked={!!field.value} onCheckedChange={field.onChange}/>
  </Field>
  return <Field data-invalid={!!error} className="min-w-0">{label}
    {spec.options ? <Choice id={spec.path} label={spec.label} items={spec.options} value={props.value} onChange={field.onChange}/>:
      spec.kind==='secret'?<InputGroup><InputGroupInput {...props} type={visible?'text':'password'}/>
        <InputGroupAddon align="inline-end"><InputGroupButton aria-label={visible?'隐藏密钥':'显示密钥'} onClick={()=>setVisible(!visible)}>{visible?<EyeOff aria-hidden/>:<Eye aria-hidden/>}</InputGroupButton></InputGroupAddon>
      </InputGroup>:<Input {...props} inputMode={spec.kind==='integer'?'numeric':spec.kind==='decimal'?'decimal':'text'} placeholder={spec.kind==='duration'?'例如 1h30m…':undefined}/>}
    {error?<FieldError id={`${spec.path}-error`}>{error.message}</FieldError>:spec.hint && <FieldDescription>{spec.hint}</FieldDescription>}
  </Field>
}

function ConfigForm({data}:{data:ConfigResponse}) {
  const client=useQueryClient()
  const [notice,setNotice]=useState('')
  const [initial,setInitial]=useState(()=>defaults(data.config))
  const {control,handleSubmit,reset,formState:{isDirty}}=useForm<Values>({resolver:zodResolver(schema),defaultValues:initial,mode:'onChange'})
  useBlocker({shouldBlockFn:()=>!window.confirm('配置尚未保存，确定离开并放弃更改？'),disabled:!isDirty,enableBeforeUnload:isDirty})
  const save=useMutation({mutationFn:async(values:Values)=>{
    const {body,changed}=changes(values,initial)
    if(!changed.length){ reset(initial);notify('没有需要保存的改动','info');return }
    const result=await post<{restart_required:string[]}>('config',body)
    if(typeof body.api_key==='string') changeKey(body.api_key)
    const restart=changed.filter(f=>f.restart || result.restart_required?.includes(f.path))
    const msg=restart.length?`已保存。重启后生效：${restart.map(f=>f.label).join('、')}。`:'配置已保存并立即生效。'
    setNotice(msg);notify(msg)
    const current={...initial}
    for(const f of changed) current[keyOf(f)]=values[keyOf(f)]
    setInitial(current);reset(current)
    void client.invalidateQueries({queryKey:['overview']})
    void client.invalidateQueries({queryKey:['package-limit']})
    await client.refetchQueries({queryKey:['config']})
    const fresh=client.getQueryData<ConfigResponse>(['config'])
    if(fresh && fresh!==data){const next=defaults(fresh.config);setInitial(next);reset(next)}
  }})
  return <form noValidate className="page" onSubmit={handleSubmit(v=>save.mutate(v))}>
    <div className="page-head"><span className="note">配置文件：<code>{data.path}</code></span><span className="note">未标记的设置保存后立即生效。</span></div>
    <fieldset disabled={save.isPending} className="page">
      {groups.map(group=><Section key={group.title} title={group.title}>
        <FieldGroup className="grid grid-cols-1 gap-x-10 sm:grid-cols-2">{group.fields.map(spec=><ConfigField key={spec.path} spec={spec} control={control}/>)}</FieldGroup>
      </Section>)}
    </fieldset>
    <div className="save-bar">
      <p className="note mr-auto" role="status">{save.error?save.error.message:isDirty?'有尚未保存的修改':notice}</p>
      <Confirm title="放弃修改" description="将恢复到上次保存的配置。" onAccept={()=>{reset(initial);save.reset()}}>
        <Button type="button" variant="outline" disabled={!isDirty||save.isPending}>放弃修改</Button>
      </Confirm>
      <Button type="submit" disabled={save.isPending}>{save.isPending?<Spinner data-icon="inline-start"/>:<Save aria-hidden data-icon="inline-start"/>}保存配置</Button>
    </div>
  </form>
}

export default function Settings() {
  const query=useQuery({queryKey:['config'],queryFn:({signal})=>get<ConfigResponse>('config',signal),gcTime:0,refetchOnReconnect:false})
  return query.data?<ConfigForm data={query.data}/>:query.error?<Problem error={query.error} retry={query.refetch}/>:<Loading/>
}
