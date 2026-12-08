import { useEffect, useState } from "react";
import { api, errorText } from "../../api/client";
import Button from "../../components/Button/Button";
import Card from "../../components/Card/Card";
import Page from "../../components/Page/Page";
import PageHeader from "../../components/PageHeader/PageHeader";
import Splash from "../../components/Splash/Splash";
import Switch from "../../components/Switch/Switch";
import { t } from "../../i18n";
import { useData } from "../../store/DataContext";
import { useSiteAppearance } from "../../store/SiteAppearanceContext";
import NotFound from "../NotFound/NotFound";
import ReleaseNotifications from "./ReleaseNotifications";
import styles from "./Admin.module.css";

function OwnerPanel() {
  const { newYear, saveNewYear } = useSiteAppearance();
  const [attempt, setAttempt] = useState(0);
  const [access, setAccess] = useState(null);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");

  useEffect(() => {
    let active = true;
    api("/admin/access").then(
      (result) => {
        if (active) setAccess({ allowed: result?.allowed === true });
      },
      (error) => {
        if (active) setAccess({ error });
      },
    );
    return () => { active = false; };
  }, [attempt]);

  if (!access) return <Splash />;
  if ((!access.error && !access.allowed) || [401, 403, 404].includes(access.error?.status)) {
    return <NotFound />;
  }

  async function toggleNewYear(event) {
    setSaving(true);
    setSaveError("");
    try {
      await saveNewYear(event.target.checked);
    } catch (error) {
      if ([401, 403, 404].includes(error.status)) setAccess({ error });
      else setSaveError(errorText(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Page>
      <PageHeader title={t("siteAdmin.title")} to="/main" />
      <Card>
        {access.allowed ? (
          <>
            <label className={styles.setting}>
              <span>
                <span className={styles.title}>{t("siteAdmin.newYear")}</span>
                <span className={styles.description}>{t("siteAdmin.newYearHint")}</span>
              </span>
              <Switch checked={newYear === true} onChange={toggleNewYear} disabled={newYear === null || saving} />
            </label>
            {saveError && <p className={styles.error} role="alert">{saveError}</p>}
          </>
        ) : (
          <>
            <p role="alert">{errorText(access.error)}</p>
            <Button onClick={() => {
              setAccess(null);
              setAttempt((value) => value + 1);
            }}>{t("siteAdmin.retry")}</Button>
          </>
        )}
      </Card>
      {access.allowed && <ReleaseNotifications />}
    </Page>
  );
}

export default function Admin() {
  const { status, currentUserId } = useData();
  if (status === "loading") return <Splash />;
  if (status === "verification" || !currentUserId) return <NotFound />;
  return <OwnerPanel key={currentUserId} />;
}
