import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import styles from "./NewYear.module.css";

const bulbs = Array.from({ length: 22 }, (_, index) => {
  const x = 25 + index * 55;
  const phase = x % 300;
  const y = 5 + 13 * (1 - ((phase - 150) / 150) ** 2);
  return { x, y };
});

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
      <svg className={styles.garland} viewBox="0 0 1200 30" preserveAspectRatio="none">
        <path className={styles.cord} d="M0 5 Q150 31 300 5 Q450 31 600 5 Q750 31 900 5 Q1050 31 1200 5" />
        {bulbs.map(({ x, y }) => (
          <g key={x} transform={`translate(${x} ${y})`} className={styles.bulb}>
            <rect x="-1.7" y="-1" width="3.4" height="4" rx="1" className={styles.socket} />
            <ellipse cy="6" rx="2.6" ry="3.8" />
          </g>
        ))}
      </svg>
      <div className={styles.snow}>
        {flakes.map((style, index) => <span key={index} className={styles.flake} style={style} />)}
      </div>
    </div>
  );
}
