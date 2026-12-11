import styles from "./Avatar.module.css";
import { useContext } from "react";
import { DataContext } from "../../store/DataContext";
import { t } from "../../i18n";
import HolidayTinsel from "../NewYear/HolidayTinsel";

const legacyTones = { sage: "mint", gray: "cream" };

export default function Avatar({ letter, tone = "green", size = 40, photo, userId, festive = false }) {
  const data = useContext(DataContext);
  const online = !!userId && userId !== data?.currentUserId && data?.presence?.[userId]?.online;
  const toneClass = styles[legacyTones[tone] ?? tone];
  const sizeStyle = { width: size, height: size, fontSize: Math.round(size * 0.4) };

  return (
    <span className={styles.wrap} style={{width:size,height:size}}>
    {photo ? <img src={photo} alt="" className={`${styles.avatar} ${styles.photo}`} style={sizeStyle} /> :
    <span className={`${styles.avatar} ${toneClass}`} style={sizeStyle}>
      {letter}
    </span>}
    {festive && <HolidayTinsel />}
    {online && <span className={styles.online} style={{width:Math.max(8,Math.round(size*.23)),height:Math.max(8,Math.round(size*.23))}} role="img" aria-label={t("presence.online")}/>}
    </span>
  );
}
