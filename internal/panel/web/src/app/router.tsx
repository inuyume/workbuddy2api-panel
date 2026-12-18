import { createHashHistory, createRootRoute, createRoute, createRouter, lazyRouteComponent, redirect } from '@tanstack/react-router'
import { Loading, Problem } from '@/components/common'
import { searchSchema } from '@/lib/search'
import { Shell } from './shell'

// Normalize bookmarked /panel/#accounts links before the router reads history.
if (/^#[a-z]/i.test(location.hash)) history.replaceState(history.state, '', '#/' + location.hash.slice(1))

const root = createRootRoute({component:Shell,validateSearch:searchSchema})
const routeTree=root.addChildren([
  createRoute({getParentRoute:()=>root,path:'/',beforeLoad:()=>{throw redirect({to:'/usage',replace:true})}}),
  createRoute({getParentRoute:()=>root,path:'usage',component:lazyRouteComponent(()=>import('@/features/usage'))}),
  createRoute({getParentRoute:()=>root,path:'accounts',component:lazyRouteComponent(()=>import('@/features/accounts'))}),
  createRoute({getParentRoute:()=>root,path:'packages',component:lazyRouteComponent(()=>import('@/features/packages'))}),
  createRoute({getParentRoute:()=>root,path:'models',component:lazyRouteComponent(()=>import('@/features/models'))}),
  createRoute({getParentRoute:()=>root,path:'taskscenter',component:lazyRouteComponent(()=>import('@/features/tasks'))}),
  createRoute({getParentRoute:()=>root,path:'logs',component:lazyRouteComponent(()=>import('@/features/logs'))}),
  createRoute({getParentRoute:()=>root,path:'config',component:lazyRouteComponent(()=>import('@/features/settings'))}),
  createRoute({getParentRoute:()=>root,path:'$',beforeLoad:()=>{throw redirect({to:'/usage',replace:true})}}),
])
export const router=createRouter({routeTree,history:createHashHistory(),defaultPreload:'intent',defaultPendingComponent:Loading,
  defaultErrorComponent:({error})=><Problem error={error instanceof Error ? error : new Error(String(error))} retry={()=>location.reload()} title="页面加载失败"/>,
})
declare module '@tanstack/react-router' {
  interface Register {router:typeof router}
}
