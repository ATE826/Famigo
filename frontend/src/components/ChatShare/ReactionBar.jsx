import {t} from "../../i18n";
import styles from "./ReactionBar.module.css";
export default function ReactionBar({message,currentUserId,onReact}){
 if(message.deleted||!message.reactions?.length)return null;
 return <div className={styles.bar} aria-label={t("chatRich.reactions")}>
 {message.reactions.map(r=><button type="button" key={r.emoji} aria-pressed={r.userIds.includes(currentUserId)} aria-label={`${r.emoji}: ${r.userIds.length}`} className={r.userIds.includes(currentUserId)?styles.mine:undefined} onPointerDown={e=>e.stopPropagation()} onClick={e=>{e.stopPropagation();onReact(r.emoji);}}>{r.emoji}<span>{r.userIds.length}</span></button>)}
 </div>;
}
