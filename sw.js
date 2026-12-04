/* Web Push only: never cache authenticated pages or API responses. */
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) =>
  event.waitUntil(self.clients.claim()),
);
function currentUser() {
  return new Promise((resolve) => {
    const request = indexedDB.open("famigo-push", 1);
    request.onupgradeneeded = () =>
      request.result.createObjectStore("settings");
    request.onerror = () => resolve(null);
    request.onsuccess = () => {
      const db = request.result,
        tx = db.transaction("settings", "readonly"),
        read = tx.objectStore("settings").get("userId");
      read.onsuccess = () => resolve(read.result);
      read.onerror = () => resolve(null);
      tx.oncomplete = () => db.close();
    };
  });
}
function internalURL(value) {
  try {
    const url = new URL(value, self.location.origin);
    return url.origin === self.location.origin
      ? url.href
      : self.location.origin + "/notifications";
  } catch {
    return self.location.origin + "/notifications";
  }
}
self.addEventListener("push", (event) =>
  event.waitUntil(
    (async () => {
      let data;
      try {
        data = event.data.json();
      } catch {
        return;
      }
      if (!data.userId || (await currentUser()) !== data.userId) return;
      await self.registration.showNotification(data.title || "Famigo", {
        body: data.body || "",
        icon: "/icons/icon-192.png",
        tag: "famigo-" + data.tag,
        data: { url: internalURL(data.url), userId: data.userId },
      });
    })(),
  ),
);
self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(
    (async () => {
      if ((await currentUser()) !== event.notification.data?.userId) return;
      const target = internalURL(event.notification.data?.url);
      const windows = await self.clients.matchAll({
        type: "window",
        includeUncontrolled: true,
      });
      for (const client of windows) {
        if (new URL(client.url).origin === self.location.origin) {
          await client.navigate(target);
          await client.focus();
          return;
        }
      }
      await self.clients.openWindow(target);
    })(),
  );
});
