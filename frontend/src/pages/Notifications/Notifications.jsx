import { useEffect, useRef, useState } from "react";
import Chip, { ChipRow } from "../../components/Chip/Chip";
import Page from "../../components/Page/Page";
import PageHeader from "../../components/PageHeader/PageHeader";
import { useData } from "../../store/DataContext";
import { daysUntilBirthday } from "../../utils/dates";
import { overdueMembers } from "../../utils/checkin";
import { getLocale, t } from "../../i18n";
import { TODAY, addDays, dateKey } from "../Calendar/data";
import styles from "./Notifications.module.css";
import NotificationRow from "./NotificationRow";
import NotificationDialog from "./NotificationDialog";

const filters = ["all", "budget", "calendar", "fridge", "chat"];



function birthdayText(days) {
  if (days === 0) return t("notifications.congratulate");
  if (days === 1) return t("notifications.tomorrow");
  return t("notifications.inDays", { count: days });
}

function birthdayItems(members, currentUserId) {
  return members
    .filter((m) => m.id !== currentUserId && m.birthday)
    .map((m) => ({ member: m, days: daysUntilBirthday(m.birthday) }))
    .filter(({ days }) => days !== null && days <= 7)
    .map(({ member, days }) => ({
      id: `bday-${member.id}`,
      day: "today",
      type: "calendar",
      tone: "terra",
      title:
        days === 0
          ? t("notifications.birthdayToday", { name: member.name })
          : t("notifications.birthdaySoon", { name: member.name }),
      text: birthdayText(days),
      time: "",
      to: "/calendar",
      read: false,
    }));
}

function safetyItems(alerts, members, checkIns, currentUserId) {
  const nameOf = (id) => members.find((m) => m.id === id)?.name ?? "";
  const sos = alerts
    .filter((a) => a.from !== currentUserId)
    .map((a) => ({
      id: `sos-${a.id}`,
      day: "today",
      type: "family",
      tone: "terra",
      title: t("safety.banner.from", { name: nameOf(a.from) }),
      text: a.place ? t(`map.places.${a.place}`) : t("safety.sos.unknownPlace"),
      time: new Date(a.at).toLocaleTimeString(getLocale(), { hour: "2-digit", minute: "2-digit" }),
      to: "/map",
      read: false,
    }));
  const overdue = overdueMembers(members, checkIns)
    .filter((m) => m.id !== currentUserId)
    .map((m) => ({
      id: `checkin-${m.id}`,
      day: "today",
      type: "family",
      tone: "terra",
      title: t("safety.checkin.overdue", { name: m.name }),
      text: t("safety.checkin.overdueTime", { time: m.checkin.time }),
      time: m.checkin.time,
      to: `/chats/${m.id}`,
      read: false,
    }));
  return [...sos, ...overdue];
}

const tones = { budget: "green", calendar: "terra", fridge: "terra", chat: "gray", family: "gray" };

// Уведомление с сервера → карточка ленты.
function fromApi(item) {
  const created = new Date(item.createdAt);
  const today = new Date();
  const key = dateKey(created);
  const day = key === dateKey(today) ? "today" : key === dateKey(addDays(today, -1)) ? "yesterday" : "earlier";
  const isNewYear = item.type === "family" && !item.familyId && item.title === "С Новым годом!";
  const time =
    day === "earlier"
      ? created.toLocaleDateString(getLocale(), { day: "numeric", month: "short" })
      : created.toLocaleTimeString(getLocale(), { hour: "2-digit", minute: "2-digit" });
  return {
    id: item.id,
    fromServer: true,
    isNewYear,
    isRelease:item.title==="Famigo"&&item.type==="family"&&!item.familyId,
    day,
    type: item.type,
    tone: tones[item.type] ?? "gray",
    title: isNewYear ? t("siteAdmin.greetingTitle") :
      item.title.startsWith("Напоминание: ") ? t("calendarExtra.reminderTitle",{title:item.title.slice(13)}) : item.title,
    text: isNewYear ? t("siteAdmin.greetingBody") :
      item.title.startsWith("Напоминание: ")&&!Number.isNaN(Date.parse(item.body))
      ? new Date(item.body).toLocaleString(getLocale())
      : item.body || ({ voice: t("chatRich.voice"), round: t("chatRich.round"), attachment: t("pushChatPreview.attachment") }[item.previewKind] ?? ""),
    time,
    to: item.link?.startsWith("/") ? item.link : "/notifications",
    read: Boolean(item.readAt),
  };
}

const days = ["today", "yesterday", "earlier"];

function Notifications() {
  const {
    members,
    currentUserId,
    notificationSettings,
    alerts,
    checkIns,
    loadNotifications,
    markNotificationRead,
    markAllNotificationsRead,
    deleteNotification,
    deleteAllNotifications,
    showError,
  } = useData();
  const hiddenKey=`famigo-dismissed-notifications:${currentUserId}:${dateKey(TODAY)}`;
  const [initialHidden]=useState(()=>{try{return new Set(JSON.parse(localStorage.getItem(hiddenKey))??[]);}catch{return new Set();}});
  const hidden=useRef(initialHidden);
  const version=useRef(0),mutations=useRef(0);
  const [details,setDetails]=useState(null),[confirmAll,setConfirmAll]=useState(false),[deletingAll,setDeletingAll]=useState(false);
  const [items, setItems] = useState(() => [
    ...safetyItems(alerts, members, checkIns, currentUserId),
    ...birthdayItems(members, currentUserId),
  ].filter(item=>!initialHidden.has(item.id)));

  useEffect(() => {
    let cancelled = false;
    const refresh=()=>{if(mutations.current)return;const stamp=version.current;loadNotifications().then(list=>{if(!cancelled&&stamp===version.current)setItems(current=>[...current.filter(item=>!item.fromServer),...list.map(fromApi)]);}).catch(showError);};
    refresh();const timer=setInterval(refresh,30000);window.addEventListener('focus',refresh);
    return () => {
      cancelled = true;clearInterval(timer);window.removeEventListener('focus',refresh);
    };
  }, [loadNotifications, showError]);
  const [filter, setFilter] = useState("all");

  const enabled = items.filter((item) => item.isNewYear || notificationSettings[item.type] !== false);
  const unreadCount = enabled.filter((item) => !item.read).length;
  const visible = enabled.filter((item) => filter === "all" || item.type === filter);

  function dismissLocal(list){for(const item of list)if(!item.fromServer)hidden.current.add(item.id);try{localStorage.setItem(hiddenKey,JSON.stringify([...hidden.current]));}catch{/* Still dismissed for this visit. */}}
  async function remove(item){version.current++;mutations.current++;try{if(item.fromServer)await deleteNotification(item.id);else dismissLocal([item]);setItems(current=>current.filter(x=>x.id!==item.id));}catch(error){showError(error);}finally{mutations.current--;}}
  async function removeAll(){if(deletingAll)return;setDeletingAll(true);version.current++;mutations.current++;try{await deleteAllNotifications();dismissLocal(items);setItems([]);setConfirmAll(false);}catch(error){showError(error);}finally{mutations.current--;setDeletingAll(false);}}
  function open(item){markRead(item.id);if(item.isRelease)setDetails(item);}
  function markRead(id) {
    const item = items.find((x) => x.id === id);
    if (item?.fromServer && !item.read) markNotificationRead(id);
    setItems(current=>current.map((x) => (x.id === id ? { ...x, read: true } : x)));
  }

  function markAllRead() {
    markAllNotificationsRead();
    setItems(current=>current.map((item) => ({ ...item, read: true })));
  }

  return (
    <Page>
      <PageHeader
        title={t("nav.notifications")}
        subtitle={unreadCount ? t("notifications.newCount", { count: unreadCount }) : t("notifications.noNew")}
        to="/main"
      />
      <div className={styles.headerActions}><button
            type="button"
            className={styles.readAll}
            disabled={unreadCount === 0}
            onClick={markAllRead}
          >
            {t("notifications.readAll")}
          </button><button type="button" className={styles.readAll} disabled={!items.length||deletingAll} onClick={()=>setConfirmAll(true)}>{t("notifications.deleteAll")}</button></div>

      <ChipRow>
        {filters.map((f) => (
          <Chip key={f} active={f === filter} onClick={() => setFilter(f)}>
            {t(`notifications.filters.${f}`)}
          </Chip>
        ))}
      </ChipRow>

      <div className={styles.list}>
        {days.map((day) => {
          const dayItems = visible.filter((item) => item.day === day);
          if (dayItems.length === 0) return null;
          return (
            <section key={day}>
              <h2 className={styles.day}>{t(`notifications.${day}`)}</h2>
              {dayItems.map(item=><NotificationRow key={item.id} item={item} onOpen={open} onDelete={remove}/>)}
            </section>
          );
        })}
        {visible.length === 0 && <p className={styles.empty}>{t("notifications.empty")}</p>}
      </div>
      {details&&<NotificationDialog item={details} onClose={()=>setDetails(null)}/>}
      {confirmAll&&<NotificationDialog confirm busy={deletingAll} onClose={()=>setConfirmAll(false)} onConfirm={removeAll}/>}
    </Page>
  );
}

export default Notifications;
