import { useEffect,useRef } from "react";
import { t } from "../../i18n";
import styles from "./Settings.module.css";
export default function CacheConfirm({busy,onCancel,onConfirm}) {
 const ref=useRef(null);
 useEffect(()=>{const node=ref.current,previous=document.activeElement;node.showModal();return()=>{node.close();previous?.focus({preventScroll:true});};},[]);
 return <dialog ref={ref} className={styles.cacheDialog} aria-labelledby="cache-confirm-title" onCancel={e=>{e.preventDefault();if(!busy)onCancel();}}>
  <h2 id="cache-confirm-title">{t("cache.confirmTitle")}</h2><p>{t("cache.confirmText")}</p>
  <div className={styles.confirmButtons}><button className={styles.cancel} disabled={busy} onClick={onCancel} autoFocus>{t("common.cancel")}</button><button className={styles.confirmAction} disabled={busy} onClick={onConfirm}>{t("cache.clear")}</button></div>
 </dialog>;
}
