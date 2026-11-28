import { Link, Navigate, useParams } from "react-router-dom";
import { useRef, useState } from "react";
import { prepareMedia } from "../../utils/media";
import { errorText } from "../../api/client";
import Avatar from "../../components/Avatar/Avatar";
import Card from "../../components/Card/Card";
import Icon from "../../components/Icon/Icon";
import Page from "../../components/Page/Page";
import PageHeader from "../../components/PageHeader/PageHeader";
import { useData } from "../../store/DataContext";
import { GROUP_CHAT_ID } from "../../utils/chats";
import { presenceText } from "../../utils/presence";
import { t } from "../../i18n";
import styles from "./ChatInfo.module.css";

function ChatInfo() {
  const { id } = useParams();
  const { members, currentUserId, chatSettings, setChatSetting, presence, familyPhoto, uploadFamilyAvatar } = useData();
  const fileInput=useRef(null);
  const [busy,setBusy]=useState(false), [error,setError]=useState("");
  async function changePhoto(e) {
    const file=e.target.files?.[0];e.target.value="";if(!file)return;
    if(file.size>5*1024*1024){setError(t("profile.fileTooBig",{count:5}));return}
    setBusy(true);setError("");
    try {const prepared=await prepareMedia(file);if(prepared?.type!=="image"){setError(t("profile.chooseImage"));return}await uploadFamilyAvatar(prepared.file)}
    catch(e){setError(errorText(e))}finally{setBusy(false)}
  }
  const actor = members.find(member => member.id === currentUserId);
  const canChangePhoto = actor?.role === "Owner" || actor?.role === "Admin";

  if (id !== GROUP_CHAT_ID) {
    return <Navigate to={`/more/family/${id}`} replace />;
  }

  const settings = chatSettings[id];
  const count = t("plural.members", { count: members.length });
  const name = t("chats.family");

  return (
    <Page>
      <PageHeader title={t("chats.about")} to={`/chats/${id}`} />

      <div className={styles.top}>
        <Avatar letter={name[0]} photo={familyPhoto} size={96} />
        <h2 className={styles.name}>{name}</h2>
        <span className={styles.count}>{count}</span>
        {canChangePhoto && <><input ref={fileInput} type="file" accept="image/*,.heic,.heif" hidden onChange={changePhoto}/><button type="button" disabled={busy} onClick={()=>fileInput.current?.click()} className={styles.photo}>
          {t("profile.changePhoto")}
        </button></>}
        {error&&<p role="alert">{error}</p>}
      </div>

      <Card flush>
        <label className={styles.setting}>
          <span className={styles.settingText}>
            <span className={styles.settingTitle}>{t("nav.notifications")}</span>
            <span className={styles.settingHint}>{t("chats.notifyHint")}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            className={styles.switch}
            checked={!settings.muted}
            onChange={(e) => setChatSetting(id, "muted", !e.target.checked)}
          />
        </label>
        <label className={styles.setting}>
          <span className={styles.settingText}>
            <span className={styles.settingTitle}>{t("chats.pin")}</span>
            <span className={styles.settingHint}>{t("chats.pinHint")}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            className={styles.switch}
            checked={settings.pinned}
            onChange={(e) => setChatSetting(id, "pinned", e.target.checked)}
          />
        </label>
      </Card>

      <Card flush>
        <h3 className={styles.membersTitle}>{t("chats.membersCount", { count: members.length })}</h3>
        {members.map((m) => (
          <Link key={m.id} to={`/more/family/${m.id}`} className={styles.member}>
            <Avatar userId={m?.id} letter={m.letter} tone={m.tone} photo={m.photo} size={44} />
            <div className={styles.memberText}>
              <span className={styles.memberName}>{m.name}</span>
              <span className={styles.memberRole}>{presenceText(presence[m.id])}</span>
            </div>
            <Icon name="chevron" size={18} className={styles.chevron} />
          </Link>
        ))}
      </Card>
    </Page>
  );
}

export default ChatInfo;
