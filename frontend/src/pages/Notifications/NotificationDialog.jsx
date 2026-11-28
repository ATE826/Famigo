import {useEffect,useRef} from "react";
import {t} from "../../i18n";
import styles from "./Notifications.module.css";
export default function NotificationDialog({item,confirm=false,busy=false,onClose,onConfirm}){
 const ref=useRef(null);
 useEffect(()=>{const node=ref.current,previous=document.activeElement;node.showModal();node.querySelector("h2")?.focus({preventScroll:true});node.scrollTop=0;return()=>{node.close();if(previous?.isConnected)previous.focus({preventScroll:true});};},[]);
 return <dialog ref={ref} className={styles.dialog} aria-labelledby="notification-dialog-title" onCancel={e=>{e.preventDefault();if(!busy)onClose();}}>
  <h2 id="notification-dialog-title" tabIndex={-1}>{confirm?t("notifications.deleteAllTitle"):item.title}</h2>
  <p className={styles.fullBody}>{confirm?t("notifications.deleteAllText"):item.text}</p>
  <div className={styles.dialogActions}>
   <button type="button" disabled={busy} onClick={onClose}>{t(confirm?"common.cancel":"common.close")}</button>
   {confirm&&<button type="button" disabled={busy} className={styles.danger} onClick={onConfirm}>{t("notifications.deleteAll")}</button>}
  </div>
 </dialog>;
}
