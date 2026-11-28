import { getLocale, t } from "../i18n";

export function presenceText(value, now = new Date()) {
 if(value?.online)return t("presence.online");
 if(!value?.lastSeenAt)return t("presence.offline");
 const date=new Date(value.lastSeenAt);
 if(!Number.isFinite(date.getTime()))return t("presence.offline");
 const days=Math.max(0,Math.round((Date.UTC(now.getFullYear(),now.getMonth(),now.getDate())-Date.UTC(date.getFullYear(),date.getMonth(),date.getDate()))/86400000));
 if(days===0)return new Intl.DateTimeFormat(getLocale(),{hour:"2-digit",minute:"2-digit"}).format(date);
 if(days===1)return t("presence.yesterday");
 return t("presence.daysAgo",{count:days});
}
