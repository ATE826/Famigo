import { useEffect, useRef, useState } from "react";
import Card from "../../components/Card/Card";
import Switch from "../../components/Switch/Switch";
import LegalLink from "../../components/LegalModal/LegalLink";
import { useData } from "../../store/DataContext";
import { api, errorText } from "../../api/client";
import {
  supported,
  preparePush,
  refreshPush,
  enablePush,
  disablePush,
  setChatPreview,
} from "../../utils/webPush";
import { getLang, t } from "../../i18n";
import styles from "./ProfileNotifications.module.css";
export default function PushSettings() {
  const { currentUserId } = useData();
  const operation = useRef(0);
  const [state, setState] = useState(null),
    [enabled, setEnabled] = useState(false),
    [preview, setPreview] = useState(false),
    [consent, setConsent] = useState(false),
    [busy, setBusy] = useState(false),
    [testResult, setTestResult] = useState(""),
    [error, setError] = useState(""),
    [permission, setPermission] = useState(() => supported() ? Notification.permission : "default");
  useEffect(() => {
    let active = true;
    if (!supported()) return;
    const refresh = async () => {
      const version = operation.current;
      setPermission(Notification.permission);
      try {
        const config = await api("/push/config");
        if (config.enabled) await preparePush();
        const status = config.enabled && await refreshPush(currentUserId, getLang(), config);
        if (!active || version !== operation.current) return;
        setState(config);
        setEnabled(status?.enabled === true);
        setPreview(status?.previewChat === true);
      } catch (e) {
        if (active && version === operation.current) setError(errorText(e));
      }
    };
    void refresh();
    window.addEventListener("focus", refresh);
    return () => {
      active = false;
      window.removeEventListener("focus", refresh);
    };
  }, [currentUserId]);
  async function toggle(value) {
    if (busy) return;
    operation.current++;
    setBusy(true);
    setError("");
    try {
      if (value) {
        await enablePush(state, currentUserId, getLang());
        setEnabled(true);
        setPreview(false);
      } else {
        await disablePush(false, currentUserId);
        setEnabled(false);
        setConsent(false);
      }
    } catch (e) {
      setError(
        e.message === "push_permission" ? t("push.permission") : errorText(e),
      );
    } finally {
      operation.current++;
      setPermission(Notification.permission);
      setBusy(false);
    }
  }
  async function togglePreview(value) {
    operation.current++;
    setBusy(true);
    setError("");
    try {
      await setChatPreview(value);
      setPreview(value);
    } catch (e) {
      setError(e.message === "push_not_subscribed" ? t("pushChatPreview.unavailable") : errorText(e));
    } finally {
      operation.current++;
      setBusy(false);
    }
  }
  async function allOff() {
    operation.current++;
    setBusy(true);
    setError("");
    try {
      await disablePush(true, currentUserId);
      setEnabled(false);
      setConsent(false);
    } catch (e) {
      setError(errorText(e));
    } finally {
      operation.current++;
      setBusy(false);
    }
  }
  async function testPush() {
    setBusy(true); setError(""); setTestResult(t("push.testPending"));
    try {
      const { id } = await api("/push/test", { method: "POST" });
      for (let i = 0; i < 10; i++) {
        await new Promise((resolve) => setTimeout(resolve, 1500));
        const result = await api(`/push/test/${id}`);
        if (result.status !== "pending") {
          setTestResult(t(result.status === "accepted" ? "push.testAccepted" : "push.testFailed"));
          return;
        }
      }
      setTestResult(t("push.testPending"));
    } catch (e) { setTestResult(""); setError(errorText(e)); }
    finally { setBusy(false); }
  }
  return (
    <Card className={styles.pushCard}>
      <h2 className={styles.pushTitle}>{t("push.title")}</h2>
      <p className={styles.hint}>{t("push.description")}</p>
      <p className={styles.hint}>{t("push.ios")}</p>
      {!supported() ? (
        <p>{t("push.unsupported")}</p>
      ) : (
        <>
          {state && !state.enabled && <p>{t("push.unavailable")}</p>}
          {permission === "denied" && <p role="status">{t("push.permission")}</p>}
          {!enabled && (
            <label className={styles.pushConsent}>
              <input
                type="checkbox"
                checked={consent}
                disabled={busy}
                onChange={(e) => setConsent(e.target.checked)}
              />
              <span>
                {t("push.consent")}{" "}
                <LegalLink doc="push">{t("push.terms")}</LegalLink>
              </span>
            </label>
          )}
          <label className={styles.row}>
            <span className={styles.text}>
              <span className={styles.title}>{t("push.device")}</span>
              <span className={styles.hint}>{t("push.browserHint")}</span>
            </span>
            <Switch
              checked={enabled && permission === "granted"}
              disabled={busy || (!enabled && (!consent || !state?.enabled || permission === "denied"))}
              onChange={(e) => void toggle(e.target.checked)}
            />
          </label>
          {enabled && permission === "granted" && (
            <label className={styles.row}>
              <span className={styles.text}>
                <span className={styles.title}>{t("pushChatPreview.title")}</span>
                <span className={styles.hint}>{t("pushChatPreview.hint")}</span>
              </span>
              <Switch checked={preview} disabled={busy} onChange={(e) => void togglePreview(e.target.checked)} />
            </label>
          )}
          {enabled && <button type="button" className={styles.pushOff} disabled={busy} onClick={testPush}>{t("push.test")}</button>}
          {testResult && <p role="status">{testResult}</p>}
        </>
      )}
      <button
        type="button"
        className={styles.pushOff}
        disabled={busy}
        onClick={allOff}
      >
        {t("push.allOff")}
      </button>
      {error && <p role="alert">{error}</p>}
    </Card>
  );
}
