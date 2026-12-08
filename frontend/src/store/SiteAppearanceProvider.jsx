import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import { SiteAppearanceContext } from "./SiteAppearanceContext";

const APPEARANCE_CACHE = "famigo-site-appearance-v1";

function readLastAppearance() {
  try {
    return localStorage.getItem(APPEARANCE_CACHE) === "new-year";
  } catch {
    return false;
  }
}

function rememberAppearance(newYear) {
  try {
    if (newYear) localStorage.setItem(APPEARANCE_CACHE, "new-year");
    else localStorage.removeItem(APPEARANCE_CACHE);
  } catch {
    // The live setting still works when storage is disabled.
  }
}

export default function SiteAppearanceProvider({ children }) {
  const [newYear, setNewYear] = useState(null);
  const [lastAppearance] = useState(readLastAppearance);
  const version = useRef(0);
  const saving = useRef(false);

  useEffect(() => {
    let active = true;
    async function refresh() {
      if (document.hidden || saving.current) return;
      const request = ++version.current;
      try {
        const appearance = await api("/site/appearance");
        if (active && request === version.current && typeof appearance?.newYear === "boolean") {
          setNewYear(appearance.newYear);
          rememberAppearance(appearance.newYear);
        }
      } catch {
        // Keep the last known appearance when the network is unavailable.
      }
    }

    void refresh();
    const timer = setInterval(refresh, 15000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      active = false;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, []);

  async function saveNewYear(value) {
    saving.current = true;
    version.current++;
    try {
      const appearance = await api("/admin/appearance", { method: "PUT", body: { newYear: value } });
      setNewYear(appearance.newYear);
      rememberAppearance(appearance.newYear);
    } finally {
      saving.current = false;
    }
  }

  const decorated = newYear ?? lastAppearance;
  return (
    <SiteAppearanceContext.Provider value={{ newYear, decorated, saveNewYear }}>
      <div data-new-year={decorated || undefined}>{children}</div>
    </SiteAppearanceContext.Provider>
  );
}
