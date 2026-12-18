import type {Identity} from '@/lib/types'
import {fmt} from '@/lib/format'

export interface Task extends Identity {
  task_code:string;title?:string;task_desc?:string;description?:string;jump_url?:string;tag?:string
  credit?:number;energy?:number;reward_buddy?:boolean;current:number;target:number
  claimed:boolean;claimable:boolean;locked:boolean;accept_status?:string;status?:string
}
export interface TaskAccount {uid:string;nickname:string;growth:Task[]|null;growth_error?:string}
export interface QueueItem extends Identity {kind:string;code:string;status:string;message?:string}
export interface Queue {started:boolean;running:boolean;total:number;conc:number;seq:number;items:QueueItem[]|null}
export interface Voucher {prize_name?:string;sku_code?:string;code?:string;valid_to?:string;granted_at?:string}
export interface VoucherAccount {uid:string;nickname:string;vouchers:Voucher[]|null;error?:string}

export function autoTask(code:string) {
  return ['chat_5','first_buddy','Model_chat_GLM5.2','RichMeow_Chat','Buddy_App','Buddy_App_QQ',
    'automation_1','Library_read','template_5','playbook_prompt','create_canvas','expert_5','Expert_team_use_3',
    'Hp_Appearance','Expert_lighthouse','skill_1','black_cat','school_season',
    'Sequential_Tasks_1','Sequential_Tasks_2','Sequential_Tasks_3','Sequential_Tasks_4','Sequential_Tasks_5','Sequential_Tasks_6','Sequential_Tasks_7'].includes(code)
}
export function taskStatus(t:Task) {
  return t.claimed?'已领取':t.claimable?'可领取':t.locked?'未解锁':t.accept_status==='accepted'?'进行中':'未接受'
}
export function reward(t:Task) {
  return [t.credit&&`+${fmt(t.credit)} 分`,t.energy&&`+${fmt(t.energy)} 能`,t.reward_buddy&&'Buddy'].filter(Boolean).join(' · ')||'—'
}
export function queueGroups(q:Queue):QueueItem[][] {
  const groups=new Map<string,QueueItem[]>()
  for(const item of q.items??[]) groups.set(item.uid,[...(groups.get(item.uid)??[]),item])
  return [...groups.values()]
}
