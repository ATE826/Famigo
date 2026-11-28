import { useEffect, useState } from "react";
import Card from "../../components/Card/Card";
import Switch from "../../components/Switch/Switch";
import LegalLink from "../../components/LegalModal/LegalLink";
import { useData } from "../../store/DataContext";
import { api, errorText } from "../../api/client";
import {
  supported,
  subscription,
  endpointHash,
  enablePush,
  disablePush,
} from "../../utils/webPush";
import { getLang, t } from "../../i18n";
import styles from "./ProfileNotifications.module.css";
export default function PushSettings() {
  const { currentUserId } = useData();
  const [state, setState] = useState(null),
    [enabled, setEnabled] = useState(false),
    [consent, setConsent] = useState(false),
    [busy, setBusy] = useState(false),
    [testResult, setTestResult] = useState(""),
    [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    if (!supported()) return;
    const refresh = async () => {
      try {
        const config = await api("/push/config");
        const sub = await subscription();
        const status = sub
          ? await api(
              "/push/subscriptions/" + (await endpointHash(sub.endpoint)),
            )
          : null;
        if (active) {
          setState(config);
          setEnabled(
            Notification.permission === "granted" && status?.enabled === true,
          );
        }
      } catch (e) {
        if (active) setError(errorText(e));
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
    setBusy(true);
    setError("");
    try {
      if (value) {
        await enablePush(state, currentUserId, getLang());
        setEnabled(true);
      } else {
        await disablePush();
        setEnabled(false);
        setConsent(false);
      }
    } catch (e) {
      setError(
        e.message === "push_permission" ? t("push.permission") : errorText(e),
      );
    } finally {
      setBusy(false);
    }
  }
  async function allOff() {
    setBusy(true);
    setError("");
    try {
      await disablePush(true);
      setEnabled(false);
      setConsent(false);
    } catch (e) {
      setError(errorText(e));
    } finally {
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
              checked={enabled}
              disabled={busy || (!enabled && (!consent || !state?.enabled))}
              onChange={(e) => void toggle(e.target.checked)}
            />
          </label>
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
