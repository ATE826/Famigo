import { useId } from "react";
import styles from "./NewYear.module.css";

const bulbs = [
  { x: 28, y: 7.4, color: "#ffbd4f" },
  { x: 84, y: 11, color: "#ff7789" },
  { x: 140, y: 7.4, color: "#81dbb4" },
];

export default function Garland({ className }) {
  const patternId = useId();

  return (
    <svg className={className} aria-hidden="true">
      <defs>
        {bulbs.map(({ color, x }) => (
          <radialGradient id={`${patternId}-glow-${x}`} key={x}>
            <stop offset="0%" stopColor={color} stopOpacity="0.85" />
            <stop offset="35%" stopColor={color} stopOpacity="0.5" />
            <stop offset="100%" stopColor={color} stopOpacity="0" />
          </radialGradient>
        ))}
        <pattern id={patternId} width="168" height="28" patternUnits="userSpaceOnUse">
          <path className={styles.cord} d="M0 3 Q84 19 168 3" />
          {bulbs.map(({ x, y, color }) => (
            <g key={x} transform={`translate(${x} ${y})`}>
              <rect x="-1.6" y="0" width="3.2" height="3.5" rx="0.8" className={styles.socket} />
              <circle cy="6" r="10" fill={`url(#${patternId}-glow-${x})`} />
              <ellipse cy="6" rx="3" ry="4" fill={color} />
              <ellipse cx="-0.5" cy="5.3" rx="1.25" ry="2" fill="#fffdf3" opacity="0.85" />
            </g>
          ))}
        </pattern>
      </defs>
      <rect width="100%" height="28" fill={`url(#${patternId})`} />
    </svg>
  );
}
