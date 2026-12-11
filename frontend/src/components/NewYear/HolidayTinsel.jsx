import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import styles from "./NewYear.module.css";

export default function HolidayTinsel() {
  const { decorated } = useSiteAppearance();
  if (!decorated) return null;

  return (
    <svg className={styles.tinsel} viewBox="0 0 54 54" fill="none" aria-hidden="true">
      <circle cx="27" cy="27" r="23.6" stroke="#28634F" strokeWidth="2.8" />
      <circle cx="27" cy="27" r="23.9" stroke="#5C9B72" strokeWidth="3.4" strokeDasharray="1 1.7" />
      <circle cx="27" cy="27" r="25" stroke="#8CB287" strokeWidth="1.5" strokeDasharray="0.8 2.2" strokeDashoffset="0.8" />
      <circle cx="27" cy="27" r="23.8" stroke="#EAB867" strokeWidth="1.8" strokeDasharray="1.3 7 0.6 5" />
    </svg>
  );
}
