export const CHUNK_SIZE=16*1024-20;
export const MAX_FILE_SIZE=100*1024*1024;
export const MAX_ACTIVE=3;
export function validMeta(m){return m&&typeof m.id==='string'&&/^[0-9a-f-]{36}$/.test(m.id)&&typeof m.name==='string'&&m.name.length>0&&m.name.length<=255&&Number.isSafeInteger(m.size)&&m.size>=0&&m.size<=MAX_FILE_SIZE&&m.chunkSize===CHUNK_SIZE&&m.total===Math.ceil(m.size/CHUNK_SIZE)}
export function safeName(name){return name.replace(/[\\/\x00-\x1f]/g,'_').slice(0,255)||'download'}
export function safeURL(text){try{if(text!==text.trim()||/\s/.test(text))return null;const u=new URL(text);return ['http:','https:'].includes(u.protocol)?u.href:null}catch{return null}}
