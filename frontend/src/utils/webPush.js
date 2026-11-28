import { api } from "../api/client";
const DB = "famigo-push";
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
export async function enablePush(config, userId, language) {
  // Call this directly from a user action, before awaiting network requests (Safari).
  const permission = await Notification.requestPermission();
  if (permission !== "granted") throw new Error("push_permission");
  await navigator.serviceWorker.register("/sw.js", {
    scope: "/",
    updateViaCache: "none",
  });
  const registration = await navigator.serviceWorker.ready;
  let sub = await registration.pushManager.getSubscription();
  if (
    sub &&
    new Uint8Array(sub.options.applicationServerKey ?? []).join(",") !==
      bytes(config.publicKey).join(",")
  ) {
    await sub.unsubscribe();
    sub = null;
  }
  if (!sub)
    sub = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: bytes(config.publicKey),
    });
  try {
    await api("/push/subscriptions", {
      method: "POST",
      body: {
        ...sub.toJSON(),
        language,
        consent: true,
        consentVersion: config.consentVersion,
      },
    });
    await identity(userId);
  } catch (error) {
    await sub.unsubscribe();
    throw error;
  }
}
export async function disablePush(all = false) {
  const sub = supported() ? await subscription() : null;
  await api("/push/subscriptions", {
    method: "DELETE",
    body: all
      ? { all: true }
      : { hash: sub ? await endpointHash(sub.endpoint) : "0".repeat(64) },
  });
  await clearLocalPush();
}
export async function clearLocalPush() {
  if (!supported()) return;
  await identity(null);
  const registration = await navigator.serviceWorker.getRegistration("/");
  if (registration) {
    for (const item of await registration.getNotifications().catch(() => []))
      item.close();
    const sub = await registration.pushManager.getSubscription();
    if (sub) await sub.unsubscribe();
  }
}
