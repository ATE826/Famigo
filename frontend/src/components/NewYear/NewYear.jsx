import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import Garland from "./Garland";
import styles from "./NewYear.module.css";

const flakes = Array.from({ length: 36 }, (_, index) => {
  const duration = 10 + (index % 7) * 2.4;
  return {
    "--flake-left": `${(index * 37 + 3) % 100}%`,
    "--flake-size": `${2 + (index % 4)}px`,
    "--flake-duration": `${duration}s`,
    "--flake-delay": -(index * 1.73 % duration) + "s",
    "--flake-drift": `${(index % 2 ? 1 : -1) * (18 + index % 20)}px`,
  };
});

export default function NewYear() {
  const { decorated } = useSiteAppearance();
  if (!decorated) return null;

  return (
    <div className={styles.decoration} aria-hidden="true">
      <Garland className={styles.garland} />
      <div className={styles.snow}>
        {flakes.map((style, index) => <span key={index} className={styles.flake} style={style} />)}
      </div>
    </div>
  );
}
