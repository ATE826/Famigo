import { t } from "../i18n";
import { cached, cachePut, cacheEpoch, cacheUser, cacheDelete } from "../utils/chatCache";

// Клиент API. Access-токен хранится только в памяти (не в localStorage):
// если на страницу проберётся чужой скрипт, достать токен из хранилища он не сможет.
// Долгий refresh-токен лежит в httpOnly-куке, которую видит только браузер.

const BASE = "/api";

let accessToken = null;
let refreshing = null;
let onSessionLost = () => {};

export class ApiError extends Error {
  constructor(status, code, message, fields = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

export function setAccessToken(token) {
  accessToken = token;
}

// Вызывается, когда сессию восстановить не удалось (refresh-токен истёк или отозван).
export function setSessionLostHandler(handler) {
  onSessionLost = handler;
}

async function parse(response) {
  if (response.status === 204) return null;
  const data = await response.json().catch(() => null);
  if (!response.ok) {
    const error = data?.error ?? {};
    throw new ApiError(response.status, error.code ?? "http_error", error.message ?? t("errors.generic"), error.fields ?? {});
  }
  return data;
}

async function send(path, { method = "GET", body, form } = {}) {
  const headers = {};
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  let response;
  try {
    response = await fetch(BASE + path, {
      method,
      headers,
      body: form ?? (body !== undefined ? JSON.stringify(body) : undefined),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network", t("errors.network"));
  }
  return parse(response);
}

// refreshSession получает новый access-токен по куке. Несколько одновременных вызовов
// объединяются в один запрос: иначе ротация токена сломала бы параллельные запросы.
export function refreshSession() {
  if (!refreshing) {
    refreshing = send("/auth/refresh", { method: "POST" })
      .then((session) => {
        setAccessToken(session.accessToken);
        return session;
      })
      .finally(() => {
        refreshing = null;
      });
  }
  return refreshing;
}

// api — обычный запрос. Если access-токен истёк (401), один раз обновляем его и повторяем.
// Сессия считается потерянной, только если сервер явно отказал в обновлении (401).
// Нет сети или «слишком много запросов» — это не повод выкидывать человека из аккаунта.
export async function api(path, options) {
  try {
    return await send(path, options);
  } catch (error) {
    if (error.status !== 401 || path.startsWith("/auth/")) throw error;
    try {
      await refreshSession();
    } catch (refreshError) {
      if (refreshError.status === 401) {
        setAccessToken(null);
        onSessionLost();
        throw error;
      }
      throw refreshError;
    }
    return send(path, options);
  }
}

// Текст ошибки для человека: по известным кодам — на языке интерфейса,
// иначе — сообщение сервера.
const KNOWN = {
  home_plan_locked: 'homeAccess.text',
  captcha_required: 'captcha.required',
  captcha_invalid: 'captcha.invalid',
  captcha_unavailable: 'captcha.unavailable',
	account_not_found: "reset.accountMissing",
  invalid_code: "errors.invalidCode",
  email_unavailable: "errors.emailUnavailable",
  network: "errors.network",
  too_many_requests: "errors.tooMany",
  email_taken: "errors.emailTaken",
  invalid_invite: "errors.invalidInvite",
  already_member: "errors.alreadyMember",
  plan_limit: "errors.planLimit",
  wrong_password: "errors.wrongPassword",
  last_home: "errors.lastHome",
  forbidden: "errors.forbidden",
  internal: "errors.generic",
};

export function errorText(error) {
  if (error?.status === 401 && error?.code === "unauthorized" && error.message) {
    return error.message;
  }
  const key = KNOWN[error?.code];
  return key ? t(key) : (error?.message ?? t("errors.generic"));
}

async function fetchMedia(path, {signal} = {}) {
  const request = () => fetch(BASE + path, {headers: accessToken ? {Authorization:`Bearer ${accessToken}`} : {}, credentials:'same-origin', signal});
  let response = await request();
  if(response.status === 401) {await refreshSession(); response=await request();}
  if(!response.ok) throw new Error(t('errors.generic'));
  return response.blob();
}
const mediaRequests = new Map();
export async function mediaBlob(path, {signal,fresh=false} = {}) {
  const version=cacheEpoch(), owner=cacheUser(), key=`${version}|${owner}|${path}|${fresh}`;
  // Storage may be blocked or slow (notably on mobile). It must never hold up media.
  let timer;
  const hit=fresh?undefined:await Promise.race([cached("media",path),new Promise(resolve=>{timer=setTimeout(resolve,200);})]);
  clearTimeout(timer);
  if(signal?.aborted)throw new DOMException("Aborted","AbortError");
  if(hit instanceof Blob && hit.size>0)return hit;
  if(hit)void cacheDelete("media",path);
  // A viewer closing must not cancel a request used by another message thumbnail.
  if(!mediaRequests.has(key))mediaRequests.set(key,(async()=>{
    const blob=await fetchMedia(path);
    if(owner===cacheUser())void cachePut("media",path,blob,version);
    return blob;
  })().finally(()=>mediaRequests.delete(key)));
  const blob=await mediaRequests.get(key);
  if(signal?.aborted)throw new DOMException("Aborted","AbortError");
  return blob;
}
