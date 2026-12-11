import { useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { t } from "../../i18n";
import sleigh from "./santa-sleigh.svg";
import styles from "./NewYear.module.css";

export default function SantaFlight({ onFinish }) {
  const flightRef = useRef(null);

  useLayoutEffect(() => {
    const flight = flightRef.current;
    if (!flight.showPopover) return;

    function raiseAbovePopup(event) {
      if (event.newState !== "open" || event.target === flight ||
          !event.target.matches?.(":modal, :popover-open")) return;
      // Reopen in the top layer ahead of any dialog opened during the flight.
      flight.hidePopover();
      flight.showPopover();
    }

    flight.showPopover();
    document.addEventListener("toggle", raiseAbovePopup, true);
    return () => {
      document.removeEventListener("toggle", raiseAbovePopup, true);
      flight.hidePopover();
    };
  }, []);

  return createPortal(
    <div ref={flightRef} className={styles.flight} popover="manual" role="status" aria-label={t("santaFlight")}>
      <img className={styles.sleigh} src={sleigh} alt="" draggable="false" onAnimationEnd={onFinish} />
    </div>,
    document.body,
  );
}
