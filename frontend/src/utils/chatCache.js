// Private to the signed-in account. Fail open to networking if storage is unavailable.
const NAME = "famigo-chat-cache", TTL = 7 * 86400000, LIMIT = 100 * 1024 * 1024;
let user = null, epoch = 0;
export const cacheEpoch = () => epoch;
export const cacheUser = () => user;
function database() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(NAME, 1);
    let expired=false;
    const timer=setTimeout(()=>{expired=true;reject(new Error("Storage timeout"));},1500);
    r.onupgradeneeded = () => r.result.createObjectStore("entries", { keyPath: "id" });
    r.onsuccess = () => {clearTimeout(timer);if(expired)r.result.close();else resolve(r.result);};
    r.onerror = r.onblocked = () => {clearTimeout(timer);expired=true;reject(r.error);};
  });
}
async function transact(mode, action) {
  let db;
  try { db = await database(); return await new Promise((resolve, reject) => {
    const tx = db.transaction("entries", mode); const result = action(tx.objectStore("entries"));
    const timer=setTimeout(()=>{try{tx.abort();}catch{/* Already completed. */}resolve(undefined);},1500);
    tx.oncomplete = () => {clearTimeout(timer);resolve(typeof result === "function" ? result() : undefined);};
    tx.onerror = tx.onabort = () => {clearTimeout(timer);reject(tx.error);};
  }); } catch { return undefined; } finally { db?.close(); }
}
export function setCacheUser(id) { if (user !== id) { epoch++; user = id; } }
export async function retainFamilyCache(owner, familyId) {
  await transact("readwrite", store => {
    const rows = store.openCursor();
    rows.onsuccess = () => {
      const cursor = rows.result;
      if (!cursor || user !== owner) return;
      const entry = cursor.value;
      const prefix = entry.kind === "messages" ? `${familyId}/` : `/families/${familyId}/`;
      if (!familyId || entry.owner !== owner || !entry.key.startsWith(prefix)) cursor.delete();
      cursor.continue();
    };
  });
}
export async function cacheBytes() {
  const owner=user;let total=0;
  const result=await transact("readonly",store=>{const r=store.openCursor();r.onsuccess=()=>{const c=r.result;if(!c)return;if(c.value.owner===owner)total+=c.value.size||0;c.continue();};return()=>total;});
  return result??null;
}
export async function cacheDelete(kind,key) {
  const owner=user;
  await transact("readwrite",store=>store.delete(`${owner}|${kind}|${key}`));
}
export async function cached(kind, key) {
  const owner = user, version = epoch; if (!owner) return;
  let value;
  await transact("readonly", store => {
    const r = store.get(`${owner}|${kind}|${key}`);
    r.onsuccess = () => {
      const row = r.result; if (!row || owner !== user || version !== epoch) return;
      if (Date.now() - row.updated > TTL) return;
      value = row.value;
    };
  });
  return owner === user && version === epoch ? value : undefined;
}
export async function cachePut(kind, key, value, version = epoch) {
  const owner = user; if (!owner || version !== epoch) return;
  const size = value instanceof Blob ? value.size : new Blob([JSON.stringify(value)]).size;
  if (size > LIMIT / 2) return;
  await transact("readwrite", store => {
    if (version !== epoch || owner !== user) return;
    const now = Date.now(), id = `${owner}|${kind}|${key}`;
    store.put({ id, owner, kind, key, value, size, updated: now, touched: now });
    const r = store.getAll(); r.onsuccess = () => {
      const rows = r.result.sort((a,b) => b.touched-a.touched); let bytes=0, histories=0;
      for (const row of rows) {
        bytes+=row.size; if(row.kind==="messages")histories++;
        if(now-row.updated>TTL || bytes>LIMIT || histories>50)store.delete(row.id);
      }
    };
  });
}
export async function clearChatCache(notify = true) {
  epoch++;
  await transact("readwrite", store => store.clear());
  if(notify)window.dispatchEvent(new Event("famigo-chat-cache-cleared"));
}
export async function invalidateChatMedia(chatId, retain) {
  if(!retain)epoch++; // An older in-flight download may not repopulate removed attachments.
  const owner=user;
  await transact("readwrite", store => { const r=store.getAll(); r.onsuccess=()=>{
    for(const row of r.result)if(row.owner===owner && row.kind==="media" && row.key.includes(`/chats/${chatId}/media/`) && (!retain || !retain.has(row.key.split("/").at(-1))))store.delete(row.id);
  }; });
}
