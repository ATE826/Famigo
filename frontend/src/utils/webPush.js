import { api } from "../api/client";
const DB = "famigo-push";
const hashKey = (userId) => `famigo-push-endpoint:${userId}`;
let pending = Promise.resolve();

function serialized(work) {
  const result = pending.then(work);
  pending = result.catch(() => {});
  return result;
}

function savedHash(userId) {
  try { return localStorage.getItem(hashKey(userId)); } catch { return null; }
}

function rememberHash(userId, hash) {
  try {
    if (hash) localStorage.setItem(hashKey(userId), hash);
    else localStorage.removeItem(hashKey(userId));
  } catch {
    // Delivery still works when local storage is unavailable.
  }
}
export function supported() {
  return (
    window.isSecureContext &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}
export function identity(userId) {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB, 1);
    request.onupgradeneeded = () =>
      request.result.createObjectStore("settings");
    request.onerror = () => reject(request.error);
    request.onsuccess = () => {
      const db = request.result,
        tx = db.transaction("settings", "readwrite");
      tx.objectStore("settings").put(userId ?? null, "userId");
      tx.oncomplete = () => {
        db.close();
        resolve();
      };
      tx.onerror = () => {
        db.close();
        reject(tx.error);
      };
    };
  });
}
export async function subscription() {
  const registration = await navigator.serviceWorker.getRegistration("/");
  return registration ? await registration.pushManager.getSubscription() : null;
}
export async function endpointHash(endpoint) {
  const bytes = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(endpoint),
  );
  return [...new Uint8Array(bytes)]
    .map((n) => n.toString(16).padStart(2, "0"))
    .join("");
}
function bytes(key) {
  return Uint8Array.from(atob(key.replace(/-/g, "+").replace(/_/g, "/")), (c) =>
    c.charCodeAt(0),
  );
}
export async function preparePush() {
  await navigator.serviceWorker.register("/sw.js", {
    scope: "/",
    updateViaCache: "none",
  });
  return navigator.serviceWorker.ready;
}

function subscribe(registration, config) {
  return registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: bytes(config.publicKey),
  });
}

export async function enablePush(config, userId, language) {
  // Safari needs a user gesture for the browser permission prompt.
  const permission = Notification.permission === "default"
    ? await Notification.requestPermission()
    : Notification.permission;
  if (permission !== "granted") throw new Error("push_permission");
  return serialized(async () => {
    const registration = await preparePush();
    let sub = await registration.pushManager.getSubscription();
    if (sub && new Uint8Array(sub.options.applicationServerKey ?? []).join(",") !== bytes(config.publicKey).join(",")) {
      await sub.unsubscribe();
      sub = null;
    }
    sub ??= await subscribe(registration, config);
    await api("/push/subscriptions", {
      method: "POST",
      body: { ...sub.toJSON(), language, consent: true, consentVersion: config.consentVersion },
    });
    await identity(userId);
    rememberHash(userId, await endpointHash(sub.endpoint));
  });
}

function subscriptionStatus(hash) {
  return api("/push/subscriptions/" + hash);
}

export function refreshPush(userId, language, config) {
  if (!userId || !supported() || Notification.permission !== "granted") return Promise.resolve(null);
  return serialized(async () => {
    let sub = await subscription();
    let hash = sub && await endpointHash(sub.endpoint);
    const previousHash = savedHash(userId);
    const status = hash && await subscriptionStatus(hash);
    if (status?.enabled) {
      rememberHash(userId, hash);
      return status;
    }
    if (!previousHash || previousHash === hash) return null;
    const previous = await subscriptionStatus(previousHash);
    if (!previous.enabled) return null;
    config ??= await api("/push/config");
    if (!config.enabled) return null;
    // Renew only an existing server subscription, with no new permission prompt.
    sub ??= await subscribe(await preparePush(), config);
    hash = await endpointHash(sub.endpoint);
    await api("/push/subscriptions", {
      method: "POST",
      body: { ...sub.toJSON(), language, previousHash },
    });
    rememberHash(userId, hash);
    return previous;
  });
}

export function setChatPreview(enabled) {
  return serialized(async () => {
    const sub = await subscription();
    if (!sub) throw new Error("push_not_subscribed");
    const hash = await endpointHash(sub.endpoint);
    await api("/push/subscriptions/" + hash, { method: "PATCH", body: { enabled } });
  });
}

export function disablePush(all, userId) {
  return serialized(async () => {
    const sub = supported() ? await subscription() : null;
    const hash = savedHash(userId) ?? (sub ? await endpointHash(sub.endpoint) : "0".repeat(64));
    await api("/push/subscriptions", { method: "DELETE", body: all ? { all: true } : { hash } });
    await clearLocalPush(userId);
  });
}

export async function clearLocalPush(userId) {
  if (!supported()) return;
  rememberHash(userId, null);
  await identity(null);
  const registration = await navigator.serviceWorker.getRegistration("/");
  if (registration) {
    for (const item of await registration.getNotifications().catch(() => []))
      item.close();
    const sub = await registration.pushManager.getSubscription();
    if (sub) await sub.unsubscribe();
  }
}
