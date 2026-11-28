import { t } from "../../i18n";
import { useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import Icon from "../Icon/Icon";
import styles from "./MessageMenu.module.css";

export default function MessageMenu({
  x,
  y,
  touch = false,
  onReply,
  onForward,
  onCopy,
  onDownload,
  onReact,
  onDelete,
  onSelect,
  onClose,
}) {
  const ref = useRef(null);
  useLayoutEffect(() => {
    const node = ref.current;
    const previous = document.activeElement;
    node.style.left = `${Math.max(12, Math.min(x, window.innerWidth - node.offsetWidth - 12))}px`;
    node.style.top = `${Math.max(12, Math.min(y, window.innerHeight - node.offsetHeight - 12))}px`;
    window.getSelection()?.removeAllRanges();
    if (!touch) node.querySelector("button")?.focus({ preventScroll: true });
    const dismiss = (e) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", dismiss);
    window.addEventListener("resize", onClose);
    window.addEventListener("scroll", onClose, true);
    return () => {
      if (node.contains(document.activeElement))
        previous?.focus({ preventScroll: true });
      window.removeEventListener("keydown", dismiss);
      window.removeEventListener("resize", onClose);
      window.removeEventListener("scroll", onClose, true);
    };
  }, [x, y, touch, onClose]);
  function navigate(e) {
    const buttons = [...ref.current.querySelectorAll("button")];
    const index = buttons.indexOf(document.activeElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      buttons[
        (index + (e.key === "ArrowDown" ? 1 : -1) + buttons.length) %
          buttons.length
      ].focus();
    }
    if (e.key === "Tab") onClose();
  }
  return createPortal(
    <div
      className={styles.backdrop}
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={ref}
        className={styles.menu}
        role="menu"
        aria-label={t("chatRich.actions")}
        onKeyDown={navigate}
      >
        {onReact&&<div className={styles.reactions} role="group" aria-label={t("chatRich.reactions")}>
          {["👍","❤️","😂","😮","😢","🙏","🔥","🎉"].map(emoji=><button key={emoji} type="button" role="menuitem" aria-label={`${t("chatRich.react")} ${emoji}`} onClick={()=>onReact(emoji)}>{emoji}</button>)}
        </div>}
        <button type="button" role="menuitem" onClick={onReply}>
          <Icon name="reply" size={19} />
          {t("chatRich.reply")}
        </button>
        <button type="button" role="menuitem" onClick={onForward}>
          <Icon name="forward" size={19} />
          {t("chatRich.forward")}
        </button>
        {onCopy && (
          <button type="button" role="menuitem" onClick={onCopy}>
            <Icon name="copy" size={19} />
            {t("chatRich.copy")}
          </button>
        )}
        {onDownload && (
          <button type="button" role="menuitem" onClick={onDownload}>
            <Icon name="download" size={19} />
            {t("chatRich.download")}
          </button>
        )}
        {onSelect && (
          <button type="button" role="menuitem" onClick={onSelect}>
            <Icon name="check" size={19} />
            {t("chatRich.select")}
          </button>
        )}
        {onDelete && (
          <button type="button" role="menuitem" onClick={onDelete}>
            <Icon name="trash" size={19} />
            {t("common.delete")}
          </button>
        )}
      </div>
    </div>,
    document.body,
  );
}
