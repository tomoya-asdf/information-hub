import { api } from './api';
export type Attachment = {fileId:string; name:string; size:number; mime:string};
export function attachment(value: unknown): Attachment | undefined {
  const file = value as Attachment;
  if (typeof file?.fileId === 'string' && /^[a-z0-9_-]{24,64}$/.test(file.fileId) && typeof file.name==='string') return file;
}
export const urlFor = (f:Attachment) => '/api/v1/files/' + f.fileId;
export function imageFile(f:Attachment){return ['image/png','image/jpeg','image/gif','image/webp'].includes(f.mime)}

const part = 1024*1024;
export function uploadKey(f: File){return 'ih-upload:'+JSON.stringify([f.name,f.size,f.lastModified]);}
export async function upload(f:File, signal:AbortSignal, update:(progress:number)=>void) {
  if (f.size>5_000_000_000) throw Error('1ファイルは最大5 GBです');
  if (!crypto.subtle) throw Error('ファイル転送には HTTPS または localhost が必要です');
  const key=uploadKey(f);
  const id=localStorage.getItem(key) ?? crypto.randomUUID();
  const base='/uploads/'+id;
  const start=await api<{parts:Record<number,string> }>(base,'POST',{name:f.name,size:f.size});
  localStorage.setItem(key,id);
  const count=Math.ceil(f.size/part);
  let next=0, done=0;
  async function send() {
    while(next<count){
      signal.throwIfAborted();
      const index=next++;
      const bytes=await f.slice(index*part,(index+1)*part).arrayBuffer();
      const hash=new Uint8Array(await crypto.subtle.digest('SHA-256',bytes));
      const digest=Array.from(hash,n=>n.toString(16).padStart(2,'0')).join('');
      if (start.parts[index] && start.parts[index]!==digest) throw Error('再開元と内容が異なります。中止して再選択してください。');
      if(!start.parts[index]){
        for(let attempt=0; ;attempt++){
          signal.throwIfAborted();
          try {
            const res=await fetch('/api/v1'+base+'/'+index+'?sha256='+digest,{method:'PUT',headers:{'Content-Type':'application/octet-stream'},body:bytes,signal});
            if(res.ok)break;
            if(res.status>=400 && res.status<500)attempt=3;
            throw Error((await res.json().catch(()=>null))?.error ?? '転送に失敗しました HTTP '+res.status);
          } catch(e) {
            if(attempt>=3 || signal.aborted)throw e;
            await new Promise(resolve=>setTimeout(resolve,400*2**attempt));
          }
        }
      }
      update(Math.round(++done/count*100));
    }
  }
  await Promise.all([send(),send()]);
  signal.throwIfAborted();
  const saved=await api<Attachment>(base+'/complete','POST',{});
  localStorage.removeItem(key);
  return saved;
}
