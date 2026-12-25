import type { Trace } from "./AgentDebugger";

// Exact prompts can exceed the browser's localStorage quota in a single game.
// Keep the small report independently readable if private storage is blocked.
async function withStore<T>(run: (store: IDBObjectStore) => () => T): Promise<T> {
  const db = await new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open("arena-replays", 1);
    req.onupgradeneeded = () => req.result.createObjectStore("traces");
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction("traces", "readwrite");
      const result = run(tx.objectStore("traces"));
      tx.oncomplete = () => resolve(result());
      tx.onabort = () => reject(tx.error);
    });
  } finally { db.close(); }
}

export function readTrace(id: string) {
  return withStore<Trace[] | undefined>(store => {
    const get = store.get(id);
    return () => get.result;
  });
}

export function saveTrace(keep: (string | undefined)[], id?: string, data?: Trace[]) {
  return withStore(store => {
    if (id && data) store.put(data, id);
    const keys = store.getAllKeys();
    keys.onsuccess = () => {
      for (const key of keys.result) if (!keep.includes(String(key))) store.delete(key);
    };
    return () => undefined;
  });
}
