import { useEffect, useState } from "react";
import { api, errorText } from "../../api/client";
import Button from "../../components/Button/Button";
import Card from "../../components/Card/Card";
import Switch from "../../components/Switch/Switch";
import { t } from "../../i18n";
import styles from "./Admin.module.css";

const endpoint = "/admin/release-notifications";

export default function ReleaseNotifications() {
  const [settings, setSettings] = useState(null);
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let active = true;
    api(endpoint).then(
      (data) => { if (active) setSettings(data); },
      (err) => { if (active) setError(errorText(err)); },
    );
    return () => { active = false; };
  }, [loadAttempt]);

  async function save(change) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      if ("enabled" in change) {
        const { enabled } = await api(endpoint, { method: "PUT", body: { enabled: change.enabled } });
        setSettings((current) => ({ ...current, enabled }));
      } else {
        const { id, publish } = change;
        await api(`${endpoint}/${id}/decision`, { method: "POST", body: { publish } });
        setSettings((current) => ({ ...current, drafts: current.drafts.filter((draft) => draft.id !== id) }));
        setNotice(t(publish ? "releaseAdmin.published" : "releaseAdmin.skipped"));
      }
    } catch (err) {
      setError(errorText(err));
      if (err.status === 409 || err.status === 404) setLoadAttempt((value) => value + 1);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <label className={styles.setting}>
        <span>
          <span className={styles.title}>{t("releaseAdmin.title")}</span>
          <span className={styles.description}>{t("releaseAdmin.hint")}</span>
        </span>
        <Switch
          checked={settings?.enabled === true}
          disabled={!settings || busy}
          onChange={(event) => void save({ enabled: event.target.checked })}
        />
      </label>
      {error && <p className={styles.error} role="alert">{error}</p>}
      {!settings && error && (
        <Button onClick={() => { setError(""); setLoadAttempt((value) => value + 1); }}>
          {t("siteAdmin.retry")}
        </Button>
      )}
      {notice && <p className={styles.description} role="status">{notice}</p>}
      {settings && (
        <div className={styles.drafts}>
          <h2 className={styles.title}>{t("releaseAdmin.drafts")}</h2>
          {!settings.drafts.length && <p className={styles.description}>{t("releaseAdmin.empty")}</p>}
          {settings.drafts.map(({ id, releaseKey, body }) => (
            <section className={styles.draft} key={id} aria-label={releaseKey}>
              <h3 className={styles.title}>{releaseKey}</h3>
              <p className={styles.draftBody}>{body}</p>
              <div className={styles.actions}>
                <Button variant="soft" disabled={busy} onClick={() => void save({ id, publish: false })}>
                  {t("releaseAdmin.skip")}
                </Button>
                <Button disabled={busy || !settings.enabled} onClick={() => void save({ id, publish: true })}>
                  {t("releaseAdmin.publish")}
                </Button>
              </div>
            </section>
          ))}
        </div>
      )}
    </Card>
  );
}
