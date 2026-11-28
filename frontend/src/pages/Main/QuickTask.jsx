import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router-dom";
import Input from "../../components/Input/Input";
import Button from "../../components/Button/Button";
import { useData } from "../../store/DataContext";
import { canManageHomes } from "../../utils/permissions";
import { errorText } from "../../api/client";
import { t } from "../../i18n";
import styles from "./QuickTask.module.css";

export default function QuickTask({ preferredHomeId, onClose }) {
  const { homes, members, currentUserId, addTask } = useData();
  const available = homes.filter((home) => !home.locked);
  const canCreateHome = canManageHomes(
    members.find((member) => member.id === currentUserId),
  );
  const [homeId, setHomeId] = useState(
    preferredHomeId ?? available[0]?.id ?? "",
  );
  const home = available.find((item) => item.id === homeId) ?? available[0];
  const [text, setText] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submitting = useRef(false);
  const ref = useRef(null);
  useEffect(() => {
    const previous = document.activeElement,
      node = ref.current;
    node.showModal();
    node.querySelector('#quick-task-text')?.focus({preventScroll:true});
    return () => {
      node.close();
      if (previous?.isConnected) previous.focus({ preventScroll: true });
    };
  }, []);
  async function submit(event) {
    event.preventDefault();
    if (submitting.current || !home) return;
    const title = text.trim();
    if (title.length < 3) {
      setError(
        t(title ? "taskCreate.tooShort" : "taskCreate.required", { count: 3 }),
      );
      return;
    }
    if (
      home.tasks.some((task) => task.text.toLowerCase() === title.toLowerCase())
    ) {
      setError(t("taskCreate.duplicate"));
      return;
    }
    submitting.current = true;
    setBusy(true);
    setError("");
    try {
      await addTask(home.id, title, description.trim());
      onClose();
    } catch (failure) {
      setError(errorText(failure));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }
  return createPortal(
    <dialog
      ref={ref}
      className={styles.dialog}
      aria-labelledby="quick-task-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget && !busy) onClose();
      }}
    >
      <h2 id="quick-task-title">{t("taskCreate.title")}</h2>
      {home ? (
        <form onSubmit={submit} className={styles.form}>
          <label className={styles.home}>
            {t("fridge.home")}
            <select
              value={home.id}
              disabled={busy}
              onChange={(event) => {
                setHomeId(event.target.value);
                setError("");
              }}
            >
              {available.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </label>
          <Input
            id="quick-task-text"
            label={t("taskCreate.task")}
            placeholder={t("taskCreate.taskPlaceholder")}
            maxLength={60}
            value={text}
            disabled={busy}
            autoFocus
            onChange={(event) => {
              setText(
                event.target.value.replace(/^\s+/, "").replace(/\s{2,}/g, " "),
              );
              setError("");
            }}
          />
          <Input
            id="quick-task-description"
            label={t("taskCreate.description")}
            placeholder={t("taskCreate.descriptionPlaceholder")}
            maxLength={300}
            value={description}
            disabled={busy}
            onChange={(event) => setDescription(event.target.value)}
          />
          {error && (
            <p role="alert" className={styles.error}>
              {error}
            </p>
          )}
          <div className={styles.actions}>
            <Button variant="soft" disabled={busy} onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={busy}>
              {t("house.addTask")}
            </Button>
          </div>
        </form>
      ) : (
        <div className={styles.form}>
          <p>
            {homes.length ? t("homeAccess.text") : t("main.quickTaskNoHome")}
          </p>
          {!homes.length && !canCreateHome && <p>{t("homes.noHomesAsk")}</p>}
          {(homes.length > 0 || canCreateHome) && (
            <Link
              to={homes.length ? "/premium" : "/more/homes/add"}
              onClick={onClose}
              className={styles.link}
            >
              {t(homes.length ? "homes.upgrade" : "homes.noHomesAction")}
            </Link>
          )}
          <Button variant="soft" onClick={onClose}>
            {t("common.cancel")}
          </Button>
        </div>
      )}
    </dialog>,
    document.body,
  );
}
