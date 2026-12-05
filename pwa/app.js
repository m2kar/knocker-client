"use strict";

document.addEventListener("DOMContentLoaded", () => {
  const storageKey = "knocker.settings";
  const heartbeat = 60_000;
  const visibleThrottle = 10_000;
  const renewal = 4 * 60 * 60 * 1_000;
  const byId = (id) => document.getElementById(id);
  const view = {
    status: byId("status"), symbol: byId("status-symbol"), label: byId("status-label"),
    address: byId("address"), detail: byId("status-detail"), knock: byId("knock"), off: byId("off"),
    autoKnock: byId("auto-knock"), keepAlive: byId("keep-alive"), account: byId("account"),
    accountLabel: byId("account-label"), form: byId("credentials"), username: byId("username"),
    password: byId("password"), showPassword: byId("show-password"), save: byId("save"),
    clear: byId("clear"), storageNote: byId("storage-note"),
  };

  let settings = loadSettings();
  let isBusy = false;
  let authFailed = false;
  let autoSuppressed = false;
  let timer;
  let lastCheckAt = 0;
  let lastIP = "";
  let lastKnockAt = 0;

  function loadSettings() {
    const defaults = { username: "", password: "", autoKnock: true, keepAlive: true };
    try {
      const saved = JSON.parse(localStorage.getItem(storageKey)) || {};
      for (const key of Object.keys(defaults)) {
        if (typeof saved[key] === typeof defaults[key]) defaults[key] = saved[key];
      }
    } catch {
      showStorageNote("无法读取本地凭证，请重新配置。");
    }
    return defaults;
  }

  function persistSettings() {
    try {
      localStorage.setItem(storageKey, JSON.stringify(settings));
      showStorageNote("");
      return true;
    } catch {
      showStorageNote("无法保存到此浏览器，本次页面会话仍可使用。");
      return false;
    }
  }

  function showStorageNote(message) {
    view.storageNote.textContent = message;
    view.storageNote.hidden = !message;
  }

  function hasCredentials() {
    return Boolean(settings.username && settings.password);
  }

  function showStatus(state, symbol, label, detail, ip = "") {
    view.status.dataset.state = state;
    view.symbol.textContent = symbol;
    view.label.textContent = label;
    view.detail.textContent = detail;
    view.address.textContent = ip;
    view.address.hidden = !ip;
  }

  function showGrant() {
    const time = new Date(lastKnockAt).toLocaleString([], {
      month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit",
    });
    showStatus("success", "●", "已放行", "最近放行 " + time, lastIP);
  }

  function refreshControls() {
    const configured = hasCredentials();
    view.knock.disabled = view.off.disabled = isBusy || !configured || authFailed;
    view.username.disabled = view.password.disabled = view.save.disabled = view.clear.disabled = isBusy;
    view.clear.hidden = !configured;
    view.accountLabel.textContent = configured ? "账号设置（当前用户：" + settings.username + "）" : "账号设置";
  }

  function mayAutomate() {
    return hasCredentials() && !authFailed && !autoSuppressed;
  }

  function syncTimer() {
    clearInterval(timer);
    if (settings.keepAlive && mayAutomate()) {
      timer = setInterval(() => {
        if (document.visibilityState === "visible") void operate("check");
      }, heartbeat);
    }
  }

  function authorization() {
    const bytes = new TextEncoder().encode(settings.username + ":" + settings.password);
    let binary = "";
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return "Basic " + btoa(binary);
  }

  async function request(path) {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 10_000);
    try {
      const response = await fetch(path + "?_=" + Date.now(), {
        method: "GET",
        headers: { Authorization: authorization() },
        cache: "no-store",
        redirect: "error",
        signal: controller.signal,
      });
      if (response.status === 401) {
        authFailed = true;
        view.account.open = true;
        syncTimer();
        throw new Error("用户名或密码错误");
      }
      if (!response.ok) throw new Error("服务端返回 HTTP " + response.status);
      if (path === "/ip") return (await response.text()).trim();
    } catch (error) {
      if (error.name === "AbortError") throw new Error("请求超时");
      if (error instanceof TypeError) throw new Error("网络异常，请检查连接");
      throw error;
    } finally {
      clearTimeout(timeout);
    }
  }

  function normalizeIP(text) {
    if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(text)) {
      const parts = text.split(".").map(Number);
      if (parts.every((part) => part <= 255)) return parts.join(".");
    }
    if (text.includes(":") && /^[\da-f:.]+$/i.test(text)) {
      try {
        return new URL("http://[" + text + "]/").hostname.slice(1, -1);
      } catch {
        // Invalid IPv6 syntax.
      }
    }
    throw new Error("IP 接口未返回有效地址");
  }

  async function operate(action) {
    if (isBusy || !hasCredentials() || authFailed || (action === "check" && autoSuppressed)) return;
    isBusy = true;
    refreshControls();
    showStatus("working", "◌", "检测中…", action === "off" ? "正在注销放行。" : "正在查询公网 IP。");
    try {
      if (action === "off") {
        await request("/all/off");
        lastIP = "";
        lastKnockAt = 0;
        autoSuppressed = true;
        syncTimer();
        showStatus("idle", "○", "未放行", "本次页面的自动放行已暂停。");
        return;
      }
      lastCheckAt = Date.now();
      const ip = normalizeIP(await request("/ip"));
      if (action === "knock" || ip !== lastIP || Date.now() - lastKnockAt >= renewal) {
        await request("/all/on");
        lastIP = ip;
        lastKnockAt = Date.now();
      }
      if (autoSuppressed) {
        autoSuppressed = false;
        syncTimer();
      }
      showGrant();
    } catch (error) {
      showStatus("error", "▲", "请求失败", error.message);
    } finally {
      isBusy = false;
      refreshControls();
    }
  }

  function hidePassword() {
    view.password.type = "password";
    view.showPassword.textContent = "显示";
  }

  view.username.value = settings.username;
  view.password.value = settings.password;
  view.autoKnock.checked = settings.autoKnock;
  view.keepAlive.checked = settings.keepAlive;
  view.account.open = !hasCredentials();
  refreshControls();

  view.username.addEventListener("input", () => view.username.setCustomValidity(""));
  view.showPassword.addEventListener("click", () => {
    if (view.password.type === "text") {
      hidePassword();
    } else {
      view.password.type = "text";
      view.showPassword.textContent = "隐藏";
    }
  });

  view.form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (isBusy) return;
    const username = view.username.value.trim();
    if (!username || username.includes(":")) {
      view.username.setCustomValidity("请输入用户名，且用户名不能包含冒号。");
      view.username.reportValidity();
      return;
    }
    settings.username = username;
    settings.password = view.password.value;
    const saved = persistSettings();
    authFailed = false;
    autoSuppressed = false;
    hidePassword();
    view.account.open = !saved;
    syncTimer();
    void operate("knock");
  });

  view.clear.addEventListener("click", () => {
    if (isBusy) return;
    settings.username = settings.password = "";
    const cleared = persistSettings();
    authFailed = false;
    autoSuppressed = false;
    lastIP = "";
    lastKnockAt = lastCheckAt = 0;
    view.username.value = view.password.value = "";
    hidePassword();
    view.account.open = true;
    syncTimer();
    refreshControls();
    showStatus("idle", "○", "待配置", cleared ? "本地凭证已清除。" : "当前会话凭证已清除，请检查浏览器存储。");
    view.username.focus();
  });

  view.autoKnock.addEventListener("change", () => {
    settings.autoKnock = view.autoKnock.checked;
    persistSettings();
  });
  view.keepAlive.addEventListener("change", () => {
    settings.keepAlive = view.keepAlive.checked;
    persistSettings();
    syncTimer();
  });
  view.knock.addEventListener("click", () => void operate("knock"));
  view.off.addEventListener("click", () => void operate("off"));
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && settings.autoKnock && mayAutomate()
        && Date.now() - lastCheckAt > visibleThrottle) {
      void operate("check");
    }
  });

  if (hasCredentials()) {
    showStatus("idle", "○", "未放行", "可手动放行当前公网 IP。");
    syncTimer();
    if (settings.autoKnock) void operate("knock");
  }
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js", { scope: "/", updateViaCache: "none" })
      .catch(() => console.warn("Knocker 离线页面初始化失败。"));
  }
});
