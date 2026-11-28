import { t } from "../../i18n";
import styles from "./SeekBar.module.css";
export default function SeekBar({value,max,disabled,onChange,className="",children}) {
 const progress=Math.min(100,Math.max(0,(value/(max||1))*100));
 return <div className={`${styles.seek} ${className}`} style={{"--seek-progress":`${progress}%`}}>
  {children||<span className={styles.rail}><span className={styles.fill}/></span>}
  <span className={styles.thumb}/>
  <input type="range" min="0" max={max||1} step="0.05" value={Math.min(value,max||1)} disabled={disabled} aria-label={t("chatRich.seek")} onPointerDown={e=>e.stopPropagation()} onClick={e=>e.stopPropagation()} onChange={e=>onChange(Number(e.target.value))}/>
 </div>;
}
