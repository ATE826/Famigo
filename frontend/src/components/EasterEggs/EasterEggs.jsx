import { useEffect, useId, useRef, useState } from "react";
import { useData } from "../../store/DataContext";
import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import { t } from "../../i18n";
import Button from "../Button/Button";
import Icon from "../Icon/Icon";
import SantaFlight from "../NewYear/SantaFlight";
import santaAudio from "../NewYear/santa-flight.mp3";
import { EasterEggContext } from "./EasterEggContext";
import styles from "./EasterEggs.module.css";

const KONAMI = ["ArrowUp", "ArrowUp", "ArrowDown", "ArrowDown", "ArrowLeft", "ArrowRight", "ArrowLeft", "ArrowRight", "KeyB", "KeyA"];
const CAT_WORDS = new Set([":cat", ":кот", ":katze", ":gato", ":猫", ":ねこ"]);
const SANTA_FLIGHT_CUE = 2.5;

export default function EasterEggs({ children }) {
  const { status, currentUserId } = useData();
  const { decorated } = useSiteAppearance();
  const enabled = status === "ready" || status === "noFamily";
  const [egg, setEgg] = useState(null);
  const [santaFlight, setSantaFlight] = useState("waiting");
  const [pets, setPets] = useState(0);
  const [owner, setOwner] = useState(currentUserId);
  const taps = useRef({ count: 0, at: 0 });
  const sequence = useRef({ count: 0, at: 0 });
  const previousFocus = useRef(null);
  const closeRef = useRef(null);
  const santaSound = useRef(null);
  const titleId = useId();
  const holidayFlight = enabled && decorated;

  if (owner !== currentUserId) {
    setOwner(currentUserId);
    setEgg(null);
    setPets(0);
  }

  if (egg === "santa" && !holidayFlight) setEgg(null);

  function openEgg(kind) {
    if (!enabled) return;
    santaSound.current?.pause();
    previousFocus.current = document.activeElement;
    setPets(0);
    setEgg(kind);
  }

  function closeEgg() {
    santaSound.current?.pause();
    setEgg(null);
    if (previousFocus.current?.isConnected) previousFocus.current.focus();
  }

  function showSanta() {
    setSantaFlight((phase) => phase === "waiting" ? "flying" : phase);
  }

  function finishFlight() {
    setSantaFlight("finished");
    if (santaSound.current?.paused) closeEgg();
  }

  function tapLogo(event) {
    if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      event.currentTarget.querySelector("[data-logo-mark]")?.animate?.(
        [{ transform: "scale(1)" }, { transform: "scale(0.92)", offset: 0.35 }, { transform: "scale(1)" }],
        { duration: 180, easing: "ease-out" },
      );
    }

    const now = Date.now();
    taps.current.count = now - taps.current.at < 1500 ? taps.current.count + 1 : 1;
    taps.current.at = now;
    if (taps.current.count < (holidayFlight ? 3 : 5)) return;
    taps.current.count = 0;
    if (!holidayFlight) {
      openEgg("council");
      return;
    }
    if (egg === "santa") return;
    previousFocus.current = null;
    setSantaFlight("waiting");
    setEgg("santa");
    const sound = santaSound.current;
    if (sound) {
      sound.currentTime = 0;
      void sound.play().catch((error) => {
        if (error.name !== "AbortError") showSanta();
      });
    } else {
      showSanta();
    }
  }

  function searchCat(value) {
    if (!CAT_WORDS.has(value.trim().toLowerCase()) || !enabled) return false;
    openEgg("cat");
    return true;
  }

  useEffect(() => { if (egg && enabled) closeRef.current?.focus(); }, [egg, enabled]);

  useEffect(() => {
    const sound = santaSound.current;
    return () => { sound?.pause(); };
  }, [holidayFlight]);

  useEffect(() => {
    if (!enabled) return undefined;
    function reset() { sequence.current = { count: 0, at: 0 }; }
    function keydown(event) {
      if (event.key === "Escape" && egg) { closeEgg(); return; }
      if (egg || event.repeat || event.ctrlKey || event.metaKey || event.altKey || event.isComposing
        || event.target.closest?.("input, textarea, select, [contenteditable]:not([contenteditable='false']), [role='textbox'], [role='dialog'], dialog")) { reset(); return; }
      const now = Date.now();
      const count = now - sequence.current.at < 3000 ? sequence.current.count : 0;
      const next = event.code === KONAMI[count] ? count + 1 : event.code === KONAMI[0] ? 1 : 0;
      sequence.current = { count: next, at: now };
      if (next === KONAMI.length) {
        previousFocus.current = document.activeElement;
        setPets(0); setEgg("level"); reset();
      }
    }
    window.addEventListener("keydown", keydown);
    window.addEventListener("blur", reset);
    return () => { window.removeEventListener("keydown", keydown); window.removeEventListener("blur", reset); reset(); };
  }, [enabled, egg]);

  return (
    <EasterEggContext.Provider value={{ tapLogo, searchCat }}>
      {children}
      {holidayFlight && (
        <audio
          ref={santaSound}
          src={santaAudio}
          preload="auto"
          onTimeUpdate={(event) => {
            if (egg === "santa" && santaFlight === "waiting" && event.currentTarget.currentTime >= SANTA_FLIGHT_CUE) {
              showSanta();
            }
          }}
          onEnded={() => { if (egg === "santa") closeEgg(); }}
          onError={() => {
            if (egg !== "santa") return;
            if (santaFlight === "finished") closeEgg();
            else showSanta();
          }}
        />
      )}
      {holidayFlight && egg === "santa" && santaFlight === "flying" && <SantaFlight onFinish={finishFlight} />}
      {enabled && egg && egg !== "santa" && (
        <aside className={styles.surprise} aria-labelledby={titleId}>
          <button ref={closeRef} type="button" className={styles.close} onClick={closeEgg} aria-label={t("common.close")}>
            <Icon name="close" size={20} />
          </button>
          <div className={styles.art} aria-hidden="true">
            {egg === "cat" ? (
              <svg viewBox="0 0 80 64" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M17 29 13 7l19 12a35 35 0 0 1 16 0L67 7l-4 22c9 27-55 31-46 0Z" />
                <path d="m26 32 5 2-5 2m28-4-5 2 5 2M37 40l3 3 3-3m-3 3v5m-12-7L7 37m20 10L8 49m44-8 21-4M53 47l19 2" />
              </svg>
            ) : <Icon name={egg === "council" ? "home" : "star"} size={48} strokeWidth={1.5} />}
          </div>
          <h2 id={titleId}>{t(`easterEggs.${egg}.title`)}</h2>
          <p>{t(`easterEggs.${egg}.text`)}</p>
          {egg === "cat" && <>
            <Button onClick={() => setPets((n) => n + 1)}>{t("easterEggs.cat.pet")}</Button>
            <p className={styles.reward} aria-live="polite">{pets >= 3 ? t("easterEggs.cat.reward") : t("easterEggs.cat.count", { count: pets })}</p>
          </>}
        </aside>
      )}
    </EasterEggContext.Provider>
  );
}
