import {withHiddenMedia} from "../utils/chatMessage";
import { cached, cachePut, cacheEpoch, setCacheUser, clearChatCache, retainFamilyCache, invalidateChatMedia } from "../utils/chatCache";
import { identity as pushIdentity, clearLocalPush, refreshPush } from "../utils/webPush";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { unitStep } from "../pages/Fridge/products";
import { DataContext } from "./DataContext";
import { initialLocations, initialSharing } from "./locations";
import { initialGallery } from "./gallery";
import { initialPlaceEvents, initialWatchedPlaces } from "./safety";
import { getLang, t } from "../i18n";
import { FREE_SUBSCRIPTION, PLANS, activePlanId } from "../utils/plans";
import { api, ApiError, errorText, refreshSession, setAccessToken, setSessionLostHandler } from "../api/client";
import { connectChatSocket } from "../api/chatSocket";
import {
  homeToApi,
  kopecksToRubles,
  localDateKey,
  mapEvent,
  mapHome,
  mapMember,
  mapMessage,
  mapOperation,
  mapProduct,
  mapSettings,
  mapSubscription,
  mergeMe,
  operationToApi,
  productToApi,
  ruDateToIso,
  settingsToApi,
  toApi,
} from "../api/mappers";

// Хранилище данных приложения. Экраны получают данные и действия в том же виде,
// что и раньше, а под капотом — запросы к API и WebSocket чата.
//
// status:
//   loading  — проверяем, есть ли сессия (кука refresh-токена);
//   guest    — не вошли: показываем вход и регистрацию;
//   noFamily — вошли, но ещё нет семьи: экран создания семьи;
//   ready    — всё загружено.
//
// Разделы «в будущих версиях» (карта, SOS, «Я в порядке», галерея) на сервере пока нет —
// их данные остаются локальными демонстрационными.

const HISTORY_MONTHS = 24;
const DAY = 86_400_000;

const monthParam = (date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;

function newClientId() {
  return `tmp-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

export default function DataProvider({ children }) {
	const [pendingVerification, setPendingVerification] = useState(() => {
		try { return JSON.parse(sessionStorage.getItem("famigo-email-verification")) ?? null; } catch { return null; }
	});
	const verifiedSession = useRef(false);
  const [status, setStatus] = useState("loading");
  const [me, setMe] = useState(null);
  const [family, setFamily] = useState(null);
  const [presence, setPresence] = useState({});
  useEffect(() => {
    if (status !== "ready" || !family?.id) return;
    let alive=true, pending=false;
    async function refresh() {
      if(document.visibilityState!=="visible" || pending)return;
      pending=true;
      try {
        await api("/me/presence",{method:"POST"});
        const result=await api(`/families/${family.id}/presence`);
        if(alive)setPresence(Object.fromEntries(result.items.map(p=>[p.userId,p])));
      } catch {if(alive)setPresence({});} finally {pending=false;}
    }
    void refresh();
    const timer=setInterval(refresh,20000);
    document.addEventListener("visibilitychange",refresh);
    window.addEventListener("online",refresh);
    return()=>{alive=false;clearInterval(timer);document.removeEventListener("visibilitychange",refresh);window.removeEventListener("online",refresh);};
  },[status,family?.id]);
  const [apiMembers, setApiMembers] = useState([]);
  const [storedHomes, setHomes] = useState([]);
  const [products, setProducts] = useState([]);
  const [operations, setOperations] = useState([]);
  const [openingBalance, setOpeningBalance] = useState(0);
  const [events, setEvents] = useState([]);
  const [typingByChat, setTypingByChat] = useState({});
  const [chatIds, setChatIds] = useState({});
  const [messages, setMessages] = useState({});
  useEffect(() => {
    if(status!=="ready" || !me?.id || !family?.id)return;
    const version=cacheEpoch(), fid=family.id;
    const timer=setTimeout(()=>{
      for(const [key,list] of Object.entries(messages)) {
        const chatId=chatIdsRef.current[key];
        if(chatId)void cachePut("messages",`${fid}/${chatId}`,list.filter(m=>!m.pending&&!m.failed).slice(-100),version);
      }
    },250);
    return()=>clearTimeout(timer);
  },[messages,status,me?.id,family?.id]);
  useEffect(()=>{
    const clear=()=>{loadedChatsRef.current=new Set();setMessages({});};
    window.addEventListener("famigo-chat-cache-cleared",clear);
    return()=>window.removeEventListener("famigo-chat-cache-cleared",clear);
  },[]);
  const [unread, setUnread] = useState({});
  const [chatSettings, setChatSettings] = useState({});
  const [subscription, setSubscription] = useState(FREE_SUBSCRIPTION);
  const [notificationSettings, setNotificationSettings] = useState({
    budget: true,
    calendar: true,
    fridge: true,
    chat: true,
    family: true,
  });
  const [unreadNotifications, setUnreadNotifications] = useState(0);
  const [toast, setToast] = useState(null);
  const [fridgeHomeId, setFridgeHomeId] = useState(null);

  // Локальные демо-данные разделов, которых нет в MVP.
  const [memberLocal, setMemberLocal] = useState({});
  const [locations] = useState(initialLocations);
  const [gallery, setGallery] = useState(initialGallery);
  const [sharing, setSharingState] = useState(initialSharing);
  const [alerts, setAlerts] = useState([]);
  const [checkIns, setCheckIns] = useState({});
  const [watchedPlaces, setWatchedPlaces] = useState(initialWatchedPlaces);
  const [placeEvents] = useState(initialPlaceEvents);

  const currentUserId = me?.id ?? null;
  const familyId = family?.id ?? null;
  const plan = PLANS[activePlanId(subscription)];
  const homes = useMemo(() => storedHomes.map((home, index) => ({ ...home, locked: index >= plan.homes })), [storedHomes, plan.homes]);

  useEffect(() => {
    if (status !== "ready" || !familyId) return undefined;
    let stopped = false;
    let busy = false;
    async function refreshPlan() {
      if (busy || document.hidden) return;
      busy = true;
      try {
        const sub = await api(`/families/${familyId}/subscription`);
        if (!stopped) {
          setSubscription(mapSubscription(sub));
          await loadHomes(familyId);
        }
      } catch (error) {
        if (!stopped && (error.status === 403 || error.status === 404)) {
          const membership = await api("/families").catch(() => null);
          if (!stopped && membership && !membership.items.some(item => item.id === familyId)) {
            setCacheUser(null);
            await clearChatCache(false);
            window.location.reload();
          }
        }
      }
      finally { busy = false; }
    }
    const timer = setInterval(refreshPlan, 30000);
    window.addEventListener("focus", refreshPlan);
    return () => { stopped = true; clearInterval(timer); window.removeEventListener("focus", refreshPlan); };
  }, [familyId, status]);

  // Ссылки для обработчиков WebSocket: им нужны свежие значения без переподключения.
  const familyRef = useRef(null);
  const savingProducts = useRef(new Set());
  const meRef = useRef(null);
  const chatIdsRef = useRef({});
  const activeChatRef = useRef(null);
  const loadedChatsRef = useRef(new Set());
  const socketRef = useRef(null);

  useEffect(() => {
    familyRef.current = familyId;
    meRef.current = currentUserId;
    chatIdsRef.current = chatIds;
  }, [familyId, currentUserId, chatIds]);

  const showError = useCallback((error) => {
    setToast({ id: Date.now(), text: errorText(error) });
  }, []);

  const dismissToast = useCallback(() => setToast(null), []);

  // Мелкие действия (галочка, ±1, закрепить чат): не ждём ответа, при ошибке — всплывающее сообщение.
  const quietly = useCallback(
    (promise) => {
      promise.catch(showError);
    },
    [showError],
  );

  // ---------- Загрузка ----------

  const base = (path = "") => `/families/${familyRef.current}${path}`;

  async function loadDetails(fid) {
    const details = await api(`/families/${fid}`);
    setFamily({ id: details.id, name: details.name, role: details.role, avatarUrl: details.avatarUrl });
    setApiMembers(details.members.map(mapMember));
    return details;
  }

  async function loadHomes(fid) {
    const { items } = await api(`/families/${fid}/homes`);
    const full = await Promise.all(
      items.map(async (h) => {
        if (h.locked) return { home: mapHome(h), products: [] };
        const [details, list] = await Promise.all([
          api(`/families/${fid}/homes/${h.id}`),
          api(`/families/${fid}/homes/${h.id}/products`),
        ]);
        return { home: mapHome(details, details.tasks), products: list.items.map(mapProduct) };
      }),
    );
    setHomes(full.map((x) => x.home));
    setProducts(full.flatMap((x) => x.products));
  }

  async function loadBudget(fid) {
    const now = new Date();
    const from = new Date(now.getFullYear(), now.getMonth() - (HISTORY_MONTHS - 1), 1);
    const before = new Date(from.getFullYear(), from.getMonth() - 1, 1);
    const [list, summary] = await Promise.all([
      api(`/families/${fid}/transactions?from=${monthParam(from)}&to=${monthParam(now)}&limit=3000`),
      // Остаток на конец месяца перед загруженной историей — точка отсчёта для графиков.
      api(`/families/${fid}/budget/summary?month=${monthParam(before)}`),
    ]);
    setOperations(list.items.map(mapOperation));
    setOpeningBalance(kopecksToRubles(summary.balance));
  }

  useEffect(()=>{
    if(status!=='ready')return;
    let active=true;
    const refresh=()=>api('/notifications/unread-count').then(data=>{if(active)setUnreadNotifications(data.count);}).catch(()=>{});
    const timer=setInterval(refresh,30000);window.addEventListener('focus',refresh);
    return()=>{active=false;clearInterval(timer);window.removeEventListener('focus',refresh);};
  },[status]);

  const loadCalendarRange=useCallback(async(from,to)=>{
    const fid=familyRef.current;if(!fid)return;
    const response=await api(`/families/${fid}/events?from=${from}&to=${to}`);
    if(familyRef.current!==fid)return;
    setEvents(previous=>[...previous.filter(e=>e.date<from||e.date>=to),...response.items.map(mapEvent)]);
  },[]);
  async function loadEvents(fid) {
    const today = new Date();
    const past = localDateKey(new Date(today.getTime() - 365 * DAY));
    const now = localDateKey(today);
    const future = localDateKey(new Date(today.getTime() + 365 * DAY));
    const [before, after] = await Promise.all([
      api(`/families/${fid}/events?from=${past}&to=${now}`),
      api(`/families/${fid}/events?from=${now}&to=${future}`),
    ]);
    setEvents([...before.items, ...after.items].map(mapEvent));
  }

  function applyChats(items) {
    const ids = {};
    const unreadMap = {};
    const settings = {};

    const seed = {};
    for (const chat of items) {
      const key = chat.kind === "family" ? "family" : chat.peerId;
      if (!key) continue; // собеседник покинул семью
      ids[key] = chat.id;
      unreadMap[key] = chat.unread;
      settings[key] = { muted: chat.muted, pinned: chat.pinned };

      if (chat.lastMessage) seed[key] = [mapMessage(chat.lastMessage)];
    }
    setChatIds(ids);
    chatIdsRef.current = ids;
    setUnread(unreadMap);
    setChatSettings(settings);

    // Для чатов, история которых ещё не загружена, показываем хотя бы последнее сообщение.
    setMessages((current) => {
      const next = { ...current };
      for (const [key, list] of Object.entries(seed)) {
        if (!loadedChatsRef.current.has(key) && !next[key]?.length) next[key] = list;
      }
      return next;
    });
  }

  async function loadChats(fid) {
    const owner=meRef.current, version=cacheEpoch();
    const { items } = await api(`/families/${fid}/chats`);
    const histories=await Promise.all(items.map(async chat=>[chat.kind==="family"?"family":chat.peerId,await cached("messages",`${fid}/${chat.id}`)]));
    if(fid!==familyRef.current || owner!==meRef.current || version!==cacheEpoch())return;
    setMessages(current=>{
      const next={...current};
      for(const [key,list] of histories)if(key && list?.length && !next[key]?.length)next[key]=list;
      return next;
    });
    applyChats(items);
  }

  async function loadFamily(fid) {
    familyRef.current = fid;
    loadedChatsRef.current = new Set();
    setMessages({});
    const [, , , , , sub, notes] = await Promise.all([
      loadDetails(fid),
      loadHomes(fid),
      loadBudget(fid),
      loadEvents(fid),
      loadChats(fid),
      api(`/families/${fid}/subscription`),
      api("/notifications/unread-count"),
    ]);
    setSubscription(mapSubscription(sub));
    setUnreadNotifications(notes.count);
  }

  async function loadAll() {
    const profile = await api("/me");
    void pushIdentity(profile.id).catch(()=>{});
    setMe(profile);
    meRef.current = profile.id;
    setCacheUser(profile.id);
    setNotificationSettings(mapSettings(profile.settings));
    const { items } = await api("/families");
    await retainFamilyCache(profile.id, items[0]?.id);
    if (items.length === 0) {
      setStatus("noFamily");
      return;
    }
    await loadFamily(items[0].id);
    setStatus("ready");
  }

  function resetSession(disconnectPush = false) {
    setCacheUser(null);
    void clearChatCache(false);
    const resetPush = disconnectPush ? clearLocalPush(meRef.current) : pushIdentity(null);
    void resetPush.catch(() => {});
    setAccessToken(null);
    socketRef.current?.close();
    socketRef.current = null;
    familyRef.current = null;
    setMe(null);
    setFamily(null);
    setApiMembers([]);
    setHomes([]);
    setProducts([]);
    setOperations([]);
    setEvents([]);
    setChatIds({});
    setMessages({});
    setUnread({});
    setSubscription(FREE_SUBSCRIPTION);
    setStatus("guest");
  }

  // При запуске пробуем восстановить сессию по куке. Нет куки (401) — человек не вошёл.
  // Нет сети или сервер перегружен — не выкидываем из аккаунта, а пробуем снова через 3 секунды.
  useEffect(() => {
    setSessionLostHandler(resetSession);
    let timer;
    let cancelled = false;
    function start() {
      refreshSession()
        .then(loadAll)
        .catch((error) => {
          if (cancelled) return;
          if (error.status === 401) setStatus(pendingVerification ? "verification" : "guest");
          else timer = setTimeout(start, 3000);
        });
    }
    start();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- только при первом запуске
  }, []);

  useEffect(() => {
    if (!currentUserId) return;
    const recover = () => {
      if (!document.hidden) void refreshPush(currentUserId, getLang()).catch(() => {});
    };
    recover();
    window.addEventListener("focus", recover);
    document.addEventListener("visibilitychange", recover);
    return () => {
      window.removeEventListener("focus", recover);
      document.removeEventListener("visibilitychange", recover);
    };
  }, [currentUserId]);

  // ---------- Вход и аккаунт ----------

  async function login(email, password, captchaToken) {
    const challenge = await api("/auth/login", { method: "POST", body: { email, password, captchaToken } });
    rememberVerification({ ...challenge, flow: "login" });
  }

  async function register({ name, email, password, birthday, captchaToken }) {
    const challenge = await api("/auth/register", {
      method: "POST",
      body: { name, email, password, birthday: ruDateToIso(birthday), acceptTerms: true, acceptData: true, captchaToken },
    });
    rememberVerification({ ...challenge, flow: "register" });
  }

  function rememberVerification(value) {
    sessionStorage.setItem("famigo-email-verification", JSON.stringify(value));
    setPendingVerification(value);
    verifiedSession.current = false;
    setStatus("verification");
  }

  async function verifyEmail(code) {
    if (!verifiedSession.current) {
      const session = await api("/auth/email/verify", { method: "POST", body: { challengeId: pendingVerification.challengeId, code } });
      setAccessToken(session.accessToken);
      verifiedSession.current = true;
    }
    await loadAll();
    sessionStorage.removeItem("famigo-email-verification");
    setPendingVerification(null);
    verifiedSession.current = false;
  }

  async function resendEmail() {
    const challenge = await api("/auth/email/resend", { method: "POST", body: { challengeId: pendingVerification.challengeId } });
    rememberVerification({ ...challenge, flow: pendingVerification.flow });
  }

  function cancelVerification() {
    sessionStorage.removeItem("famigo-email-verification");
    setPendingVerification(null);
    verifiedSession.current = false;
    setStatus("guest");
  }

  async function logout() {
    await api("/auth/logout", { method: "POST" }).catch(() => {});
    resetSession(true);
  }

  async function logoutAll() {
    await api("/auth/logout-all", { method: "POST" });
    resetSession(true);
  }

  async function deleteAccount(password) {
    await api("/me", { method: "DELETE", body: { password } });
    resetSession(true);
  }

  async function changePassword(currentPassword, newPassword) {
    const session = await api("/me/password", { method: "PUT", body: { currentPassword, newPassword } });
    setAccessToken(session.accessToken);
  }

  async function createFamily(name) {
    const details = await api("/families", { method: "POST", body: { name } });
    await loadFamily(details.id);
    setStatus("ready");
  }

  async function joinFamily(code) {
    const details = await api("/families/join", { method: "POST", body: { code } });
    await loadFamily(details.id);
    setStatus("ready");
  }

  // ---------- Профиль ----------

  async function updateProfile({ name, birthday, phone, tone }) {
    const body = {};
    if (name !== undefined) body.name = name;
    if (birthday !== undefined) body.birthday = birthday ? ruDateToIso(birthday) : "";
    // На сервер — только «+» и цифры: +7 (999) 123-45-67 → +79991234567.
    if (phone !== undefined) body.phone = phone.replace(/[^\d+]/g, "");
    if (tone !== undefined) body.avatarTone = tone;
    setMe(await api("/me", { method: "PATCH", body }));
    await loadDetails(familyRef.current);
  }

  async function uploadAvatar(file) {
    const form = new FormData();
    form.append("avatar", file);
    setMe(await api("/me/avatar", { method: "PUT", form }));
    await loadDetails(familyRef.current);
  }

  async function uploadFamilyAvatar(file) {
    const form = new FormData(); form.append("avatar",file);
    const result = await api(base("/avatar"),{method:"PUT",form});
    setFamily(current=>({...current,avatarUrl:result.avatarUrl}));
  }

  async function removeAvatar() {
    setMe(await api("/me/avatar", { method: "DELETE" }));
    await loadDetails(familyRef.current);
  }

  async function saveFood(prefs, note) {
    setMe(await api("/me/food", { method: "PUT", body: { prefs, note: note || null } }));
    await loadDetails(familyRef.current);
  }

  function setNotificationSetting(key, value) {
    const next = { ...notificationSettings, [key]: value };
    setNotificationSettings(next);
    quietly(api("/me/settings", { method: "PUT", body: settingsToApi(next, getLang()) }).then(setMe));
  }

  // Только локальные поля разделов «в будущих версиях» («Я в порядке», согласие на геолокацию).
  function updateMember(id, patch) {
    setMemberLocal((current) => ({ ...current, [id]: { ...current[id], ...patch } }));
  }

  // ---------- Семья ----------

  async function renameFamily(name) {
    await api(base(), { method: "PATCH", body: { name } });
    setFamily((current) => ({ ...current, name }));
  }

  const getInvite = useCallback(() => api(`/families/${familyRef.current}/invite`, { method: "POST" }), []);

  function updateMemberRole(id, role) {
    quietly(
      api(base(`/members/${id}`), { method: "PATCH", body: { role: toApi.role(role) } }).then(() =>
        loadDetails(familyRef.current),
      ),
    );
  }

  async function removeMember(id) {
    await api(base(`/members/${id}`), { method: "DELETE" });
    await Promise.all([loadDetails(familyRef.current), loadHomes(familyRef.current)]);
  }

  function setResidence(memberId, homeId) {
    quietly(
      api(base(`/members/${memberId}/home`), { method: "PUT", body: { homeId } }).then(() =>
        Promise.all([loadDetails(familyRef.current), loadHomes(familyRef.current)]),
      ),
    );
  }

  const addResident = (homeId, memberId) => setResidence(memberId, homeId);
  const removeResident = (_homeId, memberId) => setResidence(memberId, null);

  // ---------- Дома, дела, холодильник ----------

  async function addHome(home) {
    const created = await api(base("/homes"), { method: "POST", body: homeToApi(home) });
    await loadHomes(familyRef.current);
    return created.id;
  }

  async function updateHome(id, patch) {
    const current = homes.find((h) => h.id === id);
    await api(base(`/homes/${id}`), { method: "PUT", body: homeToApi({ ...current, ...patch }) });
    await loadHomes(familyRef.current);
  }

  async function removeHome(id) {
    await api(base(`/homes/${id}`), { method: "DELETE" });
    if (fridgeHomeId === id) setFridgeHomeId(null);
    await Promise.all([loadHomes(familyRef.current), loadDetails(familyRef.current)]);
  }

  async function addTask(homeId, text, description = "") {
    const task = await api(base(`/homes/${homeId}/tasks`), {
      method: "POST",
      body: { text, description: description || null },
    });
    setHomes((current) =>
      current.map((h) =>
        h.id === homeId
          ? { ...h, tasks: [...h.tasks, { id: task.id, text: task.text, description: task.description ?? "", done: false }] }
          : h,
      ),
    );
  }

  function patchTasks(homeId, fn) {
    setHomes((current) => current.map((h) => (h.id === homeId ? { ...h, tasks: fn(h.tasks) } : h)));
  }

  function removeTask(homeId, taskId) {
    patchTasks(homeId, (tasks) => tasks.filter((x) => x.id !== taskId));
    quietly(api(base(`/homes/${homeId}/tasks/${taskId}`), { method: "DELETE" }));
  }

  function toggleTask(homeId, taskId) {
    const task = homes.find((h) => h.id === homeId)?.tasks.find((x) => x.id === taskId);
    if (!task) return;
    patchTasks(homeId, (tasks) => tasks.map((x) => (x.id === taskId ? { ...x, done: !x.done } : x)));
    quietly(api(base(`/homes/${homeId}/tasks/${taskId}`), { method: "PATCH", body: { done: !task.done } }));
  }

  async function addProduct(product) {
    const created = await api(base(`/homes/${product.homeId}/products`), { method: "POST", body: productToApi(product) });
    setProducts((current) => [...current, mapProduct(created)]);
  }

  async function updateProduct(id, patch) {
    const current = products.find((p) => p.id === id);
    const next = { ...current, ...patch };
    const saved = await api(base(`/homes/${current.homeId}/products/${id}`), { method: "PUT", body: productToApi(next) });
    setProducts((list) => list.map((p) => (p.id === id ? mapProduct(saved) : p)));
  }

  async function changeQty(id, direction) {
    const product = products.find((p) => p.id === id);
    if (!product || savingProducts.current.has(id)) return;
    const fid = familyRef.current;
    savingProducts.current.add(id);
    const qty = Math.round((product.qty + direction * unitStep(product.unit)) * 1000) / 1000;
    try {
      if (qty > 0) {
        await updateProduct(id, { qty });
      } else {
        await api(base(`/homes/${product.homeId}/products/${id}`), { method: "DELETE" });
        setProducts(list => list.filter(item => item.id !== id));
      }
    } catch (error) {
      showError(error);
      if (fid === familyRef.current) await loadHomes(fid).catch(() => {});
    } finally {
      savingProducts.current.delete(id);
    }
  }

  // ---------- Бюджет и календарь ----------

  // Блюда от нейросети из продуктов дома. Локальная модель может думать пару минут.
  function suggestRecipes(homeId, { servings, memberIds, allMembers = true, category = "any" }) {
    return api(base(`/homes/${homeId}/recipes/suggest`), {
      method: "POST",
      body: { servings, memberIds, allMembers, category, language: getLang() },
    });
  }

  async function addOperation(operation) {
    const created = await api(base("/transactions"), { method: "POST", body: operationToApi(operation) });
    setOperations((current) => [...current, mapOperation(created)]);
  }

  async function addEvent({ title, date, time, description, place, memberIds, reminderMinutes, recurrence, duration }, eventId) {
    const startsAt = new Date(`${ruDateToIso(date)}T${time}:00`).toISOString();
    const created = await api(base(eventId?`/events/${eventId}`:"/events"), {
      method: eventId?"PUT":"POST",
      body: { title, description: description || null, startsAt, place, memberIds, reminderMinutes, recurrence, endsAt:duration?new Date(Date.parse(startsAt)+duration).toISOString():null },
    });
    await loadEvents(familyRef.current);
    return mapEvent(created);
  }

  async function getEvent(id){return mapEvent(await api(base(`/events/${id}`)));}
  async function removeEvent(id){await api(base(`/events/${id}`),{method:'DELETE'});setEvents(current=>current.filter(e=>e.seriesId!==id));}
  // ---------- Подписка и уведомления ----------

  async function subscribe(planId, period) {
    const sub = await api(base("/subscription"), { method: "POST", body: { plan: toApi.plan(planId), period } });
    setSubscription(mapSubscription(sub));
    await loadHomes(familyRef.current);
  }

  function setAutoRenew(on) {
    quietly(
      api(base(on ? "/subscription/resume" : "/subscription/cancel"), { method: "POST" }).then((sub) =>
        setSubscription(mapSubscription(sub)),
      ),
    );
  }

  const loadNotifications = useCallback(async () => {
    const { items } = await api("/notifications?limit=50");
    return items;
  }, []);
  async function deleteNotification(id) {
    try{await api(`/notifications/${id}`,{method:"DELETE"});}catch(error){if(error.status!==404)throw error;}
    quietly(api("/notifications/unread-count").then(result=>setUnreadNotifications(result.count)));
  }
  async function deleteAllNotifications() {
    await api("/notifications",{method:"DELETE"});
    setUnreadNotifications(0);
    quietly(api("/notifications/unread-count").then(result=>setUnreadNotifications(result.count)));
  }

  function markNotificationRead(id) {
    setUnreadNotifications((n) => Math.max(0, n - 1));
    quietly(api(`/notifications/${id}/read`, { method: "POST" }));
  }

  function markAllNotificationsRead() {
    setUnreadNotifications(0);
    quietly(api("/notifications/read-all", { method: "POST" }));
  }

  // ---------- Чаты (WebSocket) ----------

  const keyOfChat = (chatId) => Object.keys(chatIdsRef.current).find((key) => chatIdsRef.current[key] === chatId);

  // Добавляет сообщение в ленту, не допуская дублей: одно и то же сообщение может прийти
  // и ответом на запрос, и событием WebSocket. Временное «отправляется…» заменяется настоящим.
  function upsertMessage(key, message, clientId) {
    setMessages((current) => {
      const list = current[key] ?? [];
      if (list.some((m) => m.id === message.id)) return current;
      const pending = clientId ? list.findIndex((m) => m.id === clientId) : -1;
      const next = pending >= 0 ? list.map((m, i) => (i === pending ? message : m)) : [...list, message];
      return { ...current, [key]: next };
    });
  }

  function updateChatMessage(key,message) {
    setMessages(current=>({...current,[key]:(current[key]??[]).map(old=>{
      if(old.id!==message.id)return old;
      const hiddenMediaIds=message.hiddenMediaIds??old.hiddenMediaIds??[];
      return withHiddenMedia({...old,...message,reactions:old.reactions,reactionVersion:old.reactionVersion,hiddenMediaIds,readByAll:old.readByAll||message.readByAll},hiddenMediaIds);
    })}));
  }

  function markPendingFailed(clientId) {
    setMessages((current) => {
      const next = {};
      for (const [key, list] of Object.entries(current)) {
        next[key] = list.map((m) => (m.id === clientId ? { ...m, pending: false, failed: true } : m));
      }
      return next;
    });
  }

  function applyReadEvent(event,key) {
    const read = new Set(event.allReadIds ?? []);
    if(read.size)setMessages(current=>({...current,[key]:(current[key]??[]).map(m=>read.has(m.id)?{...m,readByAll:true}:m)}));
    if(event.userId===meRef.current)setUnread(current=>({...current,[key]:event.unread}));
  }

  const markMessagesSeen = useCallback(async (key,messageIds) => {
    const chatId=chatIdsRef.current[key];
    if(!chatId||!messageIds.length)return;
    const event=await api(base(`/chats/${chatId}/read`),{method:'POST',body:{messageIds}});
    applyReadEvent(event,key);
    // The family path is built from its ref; the function stays stable for the observer.
  },[]);

  async function handleSocketEvent(event) {
    if (event.familyId && event.familyId !== familyRef.current) return;
    let key = keyOfChat(event.chatId);
    if (!key && (event.type === "message" || event.type === "typing")) {
      // Новый личный чат, о котором мы ещё не знали.
      await loadChats(familyRef.current);
      key = keyOfChat(event.chatId);
    }
    if (!key && event.type !== "error") return;
    if(["updated","deleted","hidden"].includes(event.type))void invalidateChatMedia(event.chatId);

    switch (event.type) {
      case "reactions":
        setMessages(current=>({...current,[key]:(current[key]??[]).map(m=>m.id===event.messageId&&(event.reactionVersion??0)>=(m.reactionVersion??0)?{...m,reactions:event.reactions??[],reactionVersion:event.reactionVersion}:m)}));
        break;
      case "typing":
        setTypingByChat(current=>({...current,[key]:{userIds:event.userIds??[],expiresAt:Date.now()+7000}}));
        break;
      case "message": {
        upsertMessage(key, mapMessage(event.message), event.clientId);
        const mine = event.message.userId === meRef.current;
        if (!mine) {
          setUnread((current) => ({ ...current, [key]: (current[key] ?? 0) + 1 }));
        }
        break;
      }
      case "updated":
        updateChatMessage(key,mapMessage(event.message));
        break;
      case "read":
        applyReadEvent(event,key);
        break;
      case "hidden":
      case "deleted":
        setMessages((current) => ({
          ...current,
          [key]: (current[key] ?? []).map((m) => (m.id === event.messageId ? { ...m, text: "", details: {}, deleted: true } : m)),
        }));
        if(event.type === 'hidden')quietly(loadChats(familyRef.current));
        break;
      case "error":
        if (event.clientId) markPendingFailed(event.clientId);
        showError(new ApiError(0, event.code, event.message));
        break;
      default:
    }
  }

  const handleSocketEventRef = useRef(handleSocketEvent);
  useEffect(() => {
    handleSocketEventRef.current = handleSocketEvent;
  });

  // Подключаемся к WebSocket, когда семья загружена. После переподключения
  // догружаем список чатов: за время обрыва могли прийти сообщения.
  useEffect(() => {
    if (status !== "ready" || !familyId) return undefined;
    const socket = connectChatSocket({
      onClose: () => setTypingByChat({}),
      onEvent: (event) => handleSocketEventRef.current(event),
      onOpen: () => {
        loadChats(familyRef.current).catch(() => {});
        if (activeChatRef.current) loadHistory(activeChatRef.current, true).catch(() => {});
      },
    });
    socketRef.current = socket;
    return () => {
      socket.close();
      if (socketRef.current === socket) socketRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- переподключаемся только при смене семьи
  }, [status, familyId]);

  async function loadHistory(key, force = false) {
    const chatId = chatIdsRef.current[key];
    if (!chatId || (loadedChatsRef.current.has(key) && !force)) return;
    const fid=familyRef.current, owner=meRef.current, version=cacheEpoch();
    const { items } = await api(base(`/chats/${chatId}/messages?limit=100`));
    if(fid!==familyRef.current || owner!==meRef.current || version!==cacheEpoch())return;
    const mediaIds=new Set(items.flatMap(m=>m.details?.mediaItems?.map(x=>x.id)??(m.details?.media?[m.details.media.id]:[])));
    void invalidateChatMedia(chatId,mediaIds);
    loadedChatsRef.current.add(key);
    const history = items.map(mapMessage).reverse();
    setMessages((current) => {
      const pending = (current[key] ?? []).filter((m) => m.pending || m.failed);
      const previous=new Map((current[key]??[]).map(m=>[m.id,m]));
      const reconciled=history.map(m=>{const old=previous.get(m.id);return (old?.reactionVersion??0)>(m.reactionVersion??0)?{...m,reactions:old.reactions,reactionVersion:old.reactionVersion}:m;});
      return { ...current, [key]: [...reconciled, ...pending] };
    });
  }

  async function loadHistoryUntil(key, messageId) {
    const chatId = chatIdsRef.current[key];
    if (!chatId) return false;
    const history = [];
    let before;
    for (;;) {
      const { items } = await api(base(`/chats/${chatId}/messages?limit=100${before ? `&before=${encodeURIComponent(before)}` : ""}`));
      history.push(...items.map(mapMessage));
      if (items.some(item => item.id === messageId)) break;
      const next = items.at(-1)?.createdAt;
      if (items.length < 100 || !next || next === before) return false;
      before = next;
    }
    setMessages(current => {
      const merged = new Map(history.map(message => [message.id, message]));
      for (const message of current[key] ?? []) merged.set(message.id, message);
      return { ...current, [key]: [...merged.values()].sort((a,b) => a.createdAt.localeCompare(b.createdAt)) };
    });
    return true;
  }

  // Экран чата открыт: загружаем историю. Просмотры сообщает экран отдельно.
  const openChat = useCallback(
    (key) => {
      activeChatRef.current = key;

      loadHistory(key).catch(showError);

    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- работает через ref-ы
    [showError],
  );

  const closeChat = useCallback((key) => {
    if (activeChatRef.current === key) activeChatRef.current = null;
  }, []);

  async function ensureChat(key) {
    if (chatIdsRef.current[key]) return chatIdsRef.current[key];
    const { chatId } = await api(base("/chats/direct"), { method: "POST", body: { userId: key } });
    chatIdsRef.current = { ...chatIdsRef.current, [key]: chatId };
    setChatIds(chatIdsRef.current);
    loadedChatsRef.current.add(key);
    return chatId;
  }

  async function sendMessage(key, text) {
    const clientId = newClientId();
    const now = new Date();
    upsertMessage(key, {
      id: clientId,
      from: currentUserId,
      text,
      pending: true,
      createdAt: now.toISOString(),
      day: localDateKey(now),
      time: mapMessage({ createdAt: now.toISOString() }).time,
    });
    try {
      const chatId = await ensureChat(key);
      const sent = socketRef.current?.send({ type: "send", familyId: familyRef.current, chatId, text, clientId });
      if (!sent) {
        const message = await api(base(`/chats/${chatId}/messages`), { method: "POST", body: { text } });
        upsertMessage(key, mapMessage(message), clientId);
      }
    } catch (error) {
      markPendingFailed(clientId);
      showError(error);
    }
  }

  async function sendRichMessage(key, payload, file) {
    const chatId = await ensureChat(key);
    let result;
    if (file) {
      const form = new FormData();
      for (const item of (Array.isArray(file)?file:[file])) form.append('file', item);
      if(payload.text)form.append('text',payload.text);
      if(payload.replyId)form.append('replyId',payload.replyId);
      if(payload.kind){form.append('kind',payload.kind);form.append('duration',String(payload.duration));}
      result = await api(base(`/chats/${chatId}/media`), { method:'POST', form });
    } else {
      result = await api(base(`/chats/${chatId}/rich`), { method:'POST', body:payload });
    }
    upsertMessage(key, mapMessage(result));
    return result;
  }
  const sendTyping = useCallback((key, typing) => {
    const chatId=chatIdsRef.current[key];
    if(chatId)socketRef.current?.send({type:'typing',familyId:familyRef.current,chatId,typing});
  }, []);
  useEffect(()=>{
    const timer=setInterval(()=>setTypingByChat(current=>{
      const entries=Object.entries(current).filter(([,state])=>state.expiresAt>Date.now());
      return entries.length===Object.keys(current).length?current:Object.fromEntries(entries);
    }),1000);
    return()=>clearInterval(timer);
  },[]);
  async function deleteChatMessage(key, messageId, scope = 'all', mediaIds) {
    const chatId = await ensureChat(key);
    const subset=mediaIds?.length?`&mediaIds=${mediaIds.map(encodeURIComponent).join(',')}`:'';
    const updated=await api(base(`/chats/${chatId}/messages/${messageId}?scope=${scope}${subset}`), {method: 'DELETE'});
    void invalidateChatMedia(chatId);
    if(updated){updateChatMessage(key,mapMessage(updated));if(scope==='me')quietly(loadChats(familyRef.current));return;}
    setMessages(current => ({...current, [key]: (current[key] ?? []).map(m => m.id === messageId ? {...m, text: '', details: {}, deleted: true} : m)}));
    if(scope === 'me')quietly(loadChats(familyRef.current));
  }
  async function reactToMessage(key,messageId,emoji) {
    const chatId=await ensureChat(key);
    const result=await api(base(`/chats/${chatId}/messages/${messageId}/reaction`),{method:"PUT",body:{emoji}});
    setMessages(current=>({...current,[key]:(current[key]??[]).map(m=>m.id===messageId&&(result.reactionVersion??0)>=(m.reactionVersion??0)?{...m,reactions:result.reactions??[],reactionVersion:result.reactionVersion}:m)}));
  }
  function chatServerId(key) { return chatIdsRef.current[key]; }
  function setChatSetting(key, field, value) {
    setChatSettings((current) => ({ ...current, [key]: { ...current[key], [field]: value } }));
    quietly(ensureChat(key).then((chatId) => api(base(`/chats/${chatId}`), { method: "PATCH", body: { [field]: value } })));
  }

  // Store status keys, so language changes translate the current status at render time.
  const messagesView = useMemo(() => Object.fromEntries(Object.entries(messages).map(([key,list]) => [key,list.map(m => m.from !== currentUserId ? m : {...m,statusKey:m.failed?'chats.failed':m.pending?'chats.sending':m.readByAll?'chats.read':'chatRich.delivered'})])),[messages,currentUserId]);

  // ---------- Локальные разделы «в будущих версиях» ----------

  function addGalleryItems(items) {
    setGallery((current) => [...items, ...current]);
  }

  function removeGalleryItem(id) {
    setGallery((current) => {
      const item = current.find((g) => g.id === id);
      if (item?.url.startsWith("blob:")) URL.revokeObjectURL(item.url);
      return current.filter((g) => g.id !== id);
    });
  }

  function setSharing(value) {
    setSharingState((current) => ({ ...current, [currentUserId]: value }));
  }

  function sendSos() {
    const place = plan.geo ? (locations[currentUserId]?.place ?? null) : null;
    setAlerts((current) => [
      { id: `sos-${Date.now()}`, from: currentUserId, place, at: new Date().toISOString(), resolved: false, seenBy: [] },
      ...current,
    ]);
    sendMessage("family", t("safety.sos.chatMessage", { place: place ? t(`map.places.${place}`) : t("safety.sos.unknownPlace") }));
  }

  function resolveSos(id) {
    setAlerts((current) => current.map((a) => (a.id === id ? { ...a, resolved: true } : a)));
  }

  const seeSos = useCallback((id) => {
    setAlerts((current) => current.map((a) => (a.id === id ? { ...a, seenBy: [...a.seenBy, currentUserId] } : a)));
  }, [currentUserId]);

  function checkIn() {
    setCheckIns((current) => ({ ...current, [currentUserId]: new Date().toISOString() }));
  }

  function watchPlace(id, value) {
    setWatchedPlaces((current) => ({ ...current, [id]: value }));
  }

  // Участники: данные с сервера + свои личные поля из /me + локальные поля будущих разделов.
  const members = useMemo(
    () =>
      apiMembers.map((m) => {
        const local = memberLocal[m.id] ? { ...m, ...memberLocal[m.id] } : m;
        return m.id === currentUserId ? mergeMe(local, me) : local;
      }),
    [apiMembers, me, memberLocal, currentUserId],
  );

  return (
    <DataContext.Provider
      value={{
        status,
		pendingVerification,
		verifyEmail,
		resendEmail,
		cancelVerification,
        login,
        register,
        logout,
        logoutAll,
        deleteAccount,
        changePassword,
        createFamily,
        joinFamily,
        me,
        updateProfile,
        uploadAvatar,
        removeAvatar,
        saveFood,
        familyId,
        familyName: family?.name ?? "",
        familyPhoto: family?.avatarUrl ?? null,
        presence: status === "ready" ? presence : {},
        uploadFamilyAvatar,
        renameFamily,
        getInvite,
        homes,
        members,
        notificationSettings,
        setNotificationSetting,
        unreadNotifications,
        loadNotifications,
        deleteNotification,
        deleteAllNotifications,
        markNotificationRead,
        markAllNotificationsRead,
        toast,
        dismissToast,
        showError,
        locations,
        alerts,
        sendSos,
        resolveSos,
        seeSos,
        checkIns,
        checkIn,
        watchedPlaces,
        watchPlace,
        placeEvents,
        sharing,
        setSharing,
        subscription,
        plan,
        subscribe,
        setAutoRenew,
        gallery,
        addGalleryItems,
        removeGalleryItem,
        currentUserId,
        canUseAlcohol: me?.canUseAlcohol === true,
        products,
        operations,
        openingBalance,
        events,
        addEvent, getEvent, removeEvent, loadCalendarRange,
        messages: messagesView,
        unread,
        chatSettings,
        sendMessage,
        sendRichMessage,
        deleteChatMessage,
        reactToMessage,
        sendTyping,
        typingByChat,
        chatServerId,
        openChat,
        markMessagesSeen,
        loadHistoryUntil,
        closeChat,
        setChatSetting,
        addOperation,
        fridgeHomeId,
        setFridgeHomeId,
        addHome,
        updateHome,
        removeHome,
        addTask,
        removeTask,
        toggleTask,
        addResident,
        removeResident,
        removeMember,
        updateMember,
        updateMemberRole,
        addProduct,
        updateProduct,
        changeQty,
        suggestRecipes,
      }}
    >
      {children}
    </DataContext.Provider>
  );
}
