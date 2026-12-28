import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { loadWorkspaceClients } from '../server/clients'
import { receivableClient } from '../server/finance-receivables'
import { receivableKey } from '../lib/receivable-key'
import { NATIVE_FIELD_CLASS } from '../lib/app-form'
import { Input } from './ui/input'

export function ReceivableClient({workspaceId, locale, clientId, engagementId, change}: {
  workspaceId:number; locale:string; clientId:string; engagementId:string
  change:(clientId:string, engagementId:string)=>void
}) {
  const t=(en:string,es:string)=>locale==='es'?es:en
  const [q,setQuery]=useState('')
  const [page,setPage]=useState(1)
  const search = useRef<HTMLInputElement>(null)
  const focusAfterClear = useRef(false)
  function clear() {
    focusAfterClear.current = true
    change('', '')
  }
  useEffect(() => {
    if (!focusAfterClear.current) return
    focusAfterClear.current = false
    search.current?.focus()
  }, [clientId, engagementId])
  const clients=useQuery({
    queryKey:['receivable-clients',workspaceId,q,page],
    enabled:!clientId,
    retry:false,
    queryFn:async()=>{
      const result=await loadWorkspaceClients({data:{workspaceId,q,page}})
      if(result.status!=='ok')return null
      const {clients,total,limit}=result.clients
      return {clients,total,limit}
    },
  })
  const selected=useQuery({
    queryKey:['receivable-client',workspaceId,clientId],
    enabled:!!clientId,
    retry:false,
    queryFn:()=>receivableClient({data:{workspaceId,clientId}}),
  })
  const list=clients.isError?null:clients.data
  const client=selected.isError?null:selected.data
  const action='min-h-11 min-w-11 px-2 underline'
  return <fieldset className="min-w-0 max-w-full space-y-2 break-words">
    <legend>{t('Client','Cliente')}</legend>
    <input type="hidden" name="clientId" value={clientId}/>
    <input type="hidden" name="engagementId" value={engagementId}/>
    {clientId ? <>
      <strong role="status">{client?.displayName || (selected.isFetching?t('Loading…','Cargando…'):t('Name unavailable','Nombre no disponible'))} · {clientId.replace(/^key:/,'')}</strong>
      {!client?.displayName&&!selected.isFetching&&<button type="button" className={action} onClick={()=>selected.refetch()}>{t('Retry','Reintentar')}</button>}
      <button id="client" type="button" className={action} onClick={clear}>{t('Change or clear','Cambiar o quitar')}</button>
      <label className="block">{t('Engagement (optional)','Gestión (opcional)')}
        <select id="engagement" className={NATIVE_FIELD_CLASS} value={engagementId} onChange={event=>change(clientId,event.target.value)}>
          <option value="">{t('None','Ninguna')}</option>
          {engagementId&&!client?.engagements.some(e=>receivableKey(e.id)===engagementId)&&<option value={engagementId}>{engagementId}</option>}
          {client?.engagements.map(e=><option key={e.id} value={receivableKey(e.id)}>{e.name} · {e.id}</option>)}
        </select>
      </label>
    </> : <>
      {engagementId&&<p>{t('Engagement','Gestión')} · {engagementId.replace(/^key:/,'')} <button type="button" className={action} onClick={clear}>{t('Clear','Quitar')}</button></p>}
      <label>{t('Search by name','Buscar por nombre')}<Input ref={search} type="search" value={q} onChange={event=>{setQuery(event.target.value);setPage(1)}} onKeyDown={event=>{if(event.key==='Enter')event.preventDefault()}}/></label>
      {!list&&clients.isFetching?<p role="status">{t('Loading…','Cargando…')}</p>:!list?<div>
        <p role="alert">{t('Clients unavailable','Clientes no disponibles')}</p>
        <button type="button" className={action} onClick={()=>clients.refetch()}>{t('Retry','Reintentar')}</button>
      </div>:<>
        {!list.clients.length&&<p role="status">{t('No matches','Sin coincidencias')}</p>}
        <ul className="max-h-40 overflow-auto">{list.clients.map(c=><li key={c.id}>
          <button type="button" className="min-h-11 text-left underline" onClick={()=>change(receivableKey(c.id),'')}>{c.displayName} · {c.email||c.phone} · {c.id}</button>
        </li>)}</ul>
        {page>1&&<button type="button" className={action} onClick={()=>setPage(page-1)}>{t('Previous','Anterior')}</button>}
        {page*list.limit<list.total&&<button type="button" className={action} onClick={()=>setPage(page+1)}>{t('Next','Siguiente')}</button>}
      </>}
    </>}
  </fieldset>
}
