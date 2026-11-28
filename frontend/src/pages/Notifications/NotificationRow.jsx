import {useRef,useState} from "react";
import {Link} from "react-router-dom";
import Icon from "../../components/Icon/Icon";
import {t} from "../../i18n";
import styles from "./Notifications.module.css";
const icons={fridge:"fridge",calendar:"calendar",chat:"chat",budget:"wallet",family:"users"};
export default function NotificationRow({item,onOpen,onDelete}){
 const gesture=useRef(null),suppress=useRef(false);
 const [offset,setOffset]=useState(0),[busy,setBusy]=useState(false),[dragging,setDragging]=useState(false);
 async function remove(){if(busy)return;setBusy(true);try{await onDelete(item);}finally{setBusy(false);setOffset(0);}}
 const content=<><span className={`${styles.icon} ${styles[item.tone]}`}><Icon name={icons[item.type]??"bell"} size={20} strokeWidth={1.8}/></span><span className={styles.text}><span className={styles.title}>{item.title}</span><span className={`${styles.body} ${item.isRelease?styles.preview:""}`}>{item.text}</span></span><span className={styles.meta}><span className={styles.time}>{item.time}</span>{!item.read&&<span className={styles.dot} aria-label={t("notifications.unread")}/>}</span></>;
 function open(e){if(busy){e.preventDefault();return;}onOpen(item);}
 return <div className={styles.swipeRow} aria-busy={busy} data-notification-id={item.id}>
  {offset<0&&<button type="button" className={styles.swipeDelete} disabled={busy} onClick={remove}>{t("common.delete")}</button>}
  <div className={`${styles.rowContent} ${item.read?"":styles.unread}`} style={{transform:`translateX(${offset}px)`,transition:dragging?"none":undefined}}
   onPointerDown={e=>{if(e.pointerType!=="touch"||e.target.closest(`.${styles.deleteOne}`)||busy)return;gesture.current={x:e.clientX,y:e.clientY,offset};}}
   onPointerMove={e=>{const g=gesture.current;if(!g)return;const dx=e.clientX-g.x,dy=e.clientY-g.y;if(!g.horizontal&&Math.abs(dy)>12&&Math.abs(dy)>Math.abs(dx)){gesture.current=null;setDragging(false);return;}if(Math.abs(dx)>12&&Math.abs(dx)>Math.abs(dy)){g.horizontal=true;setDragging(true);try{e.currentTarget.setPointerCapture(e.pointerId);}catch{/* Pointer may have been cancelled. */}setOffset(Math.max(-96,Math.min(0,g.offset+dx)));}}}
   onPointerUp={e=>{const g=gesture.current;gesture.current=null;setDragging(false);if(!g?.horizontal)return;suppress.current=true;setTimeout(()=>{suppress.current=false;},400);if(e.clientX-g.x < -130)void remove();else setOffset(g.offset+e.clientX-g.x< -40?-96:0);}}
   onPointerCancel={()=>{gesture.current=null;setDragging(false);setOffset(0);}}
   onClickCapture={e=>{if(suppress.current){e.preventDefault();e.stopPropagation();suppress.current=false;}}}>
   {item.isRelease?<button type="button" className={styles.item} onClick={open}>{content}</button>:<Link className={styles.item} to={item.to} onClick={open}>{content}</Link>}
   <button type="button" className={styles.deleteOne} disabled={busy} onClick={remove} aria-label={`${t("common.delete")}: ${item.title}`}><Icon name="trash" size={18}/></button>
  </div>
 </div>;
}
