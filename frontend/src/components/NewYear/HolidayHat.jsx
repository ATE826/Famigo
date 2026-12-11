import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import styles from "./NewYear.module.css";

export default function HolidayHat() {
  const { decorated } = useSiteAppearance();
  if (!decorated) return null;

  return (
    <svg className={styles.hat} viewBox="0 0 40 29" aria-hidden="true">
      <path fill="#C64F57" d="M8 21Q8 10 18 5C25 1 32 7 34 15Q29 11 25 13L29 21Z" />
      <path fill="#A13642" d="M24 13Q28 9 34 15L33 18Q29 13 25 15Z" />
      <rect x="5" y="19" width="27" height="7" rx="3.5" fill="#FFF6E7" />
      <circle cx="34" cy="17" r="4" fill="#FFF6E7" />
    </svg>
  );
}
