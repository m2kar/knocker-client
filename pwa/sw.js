"use strict";

const cacheName = "knocker-shell-v1";
const shellPaths = new Set(["/", "/index.html", "/style.css", "/app.js", "/manifest.json", "/icon.svg"]);

self.addEventListener("install", (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(cacheName);
    await cache.addAll([...shellPaths].map((path) => new Request(path, { cache: "reload" })));
    await self.skipWaiting();
  })());
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys();
    await Promise.all(keys.filter((key) => key.startsWith("knocker-shell-") && key !== cacheName)
      .map((key) => caches.delete(key)));
    await self.clients.claim();
  })());
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin || url.pathname === "/ip" || url.pathname.startsWith("/all/")) {
    return;
  }
  if (request.method !== "GET" || !shellPaths.has(url.pathname)) return;
  event.respondWith(networkFirst(request, url.pathname));
});

async function networkFirst(request, path) {
  let response;
  try {
    response = await fetch(request, { cache: "no-cache" });
  } catch {
    // The network can be unavailable while a cached shell is still usable.
  }
  if (response?.ok && !response.redirected) {
    try {
      const cache = await caches.open(cacheName);
      await cache.put(path, response.clone());
    } catch {
      // Cache limits must not interrupt a successful online request.
    }
    return response;
  }
  if (!response || response.status >= 500) {
    const cached = await caches.match(path, { cacheName });
    if (cached) return cached;
  }
  return response || Response.error();
}
