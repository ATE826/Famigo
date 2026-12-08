import { Navigate, useLocation } from "react-router-dom";
import Login from "../pages/Login/Login";
import Register from "../pages/Register/Register";
import Splash from "../components/Splash/Splash";
import HolidayHat from "../components/NewYear/HolidayHat";
import { useData } from "../store/DataContext";
import { useSiteAppearance } from "../store/SiteAppearanceContext";
import { t } from "../i18n";
import styles from "./AuthLayout.module.css";

export default function AuthLayout() {
  const { pathname } = useLocation();
  const mode = pathname === "/register" ? "register" : "login";
  const { status } = useData();
  const { decorated } = useSiteAppearance();

  // Уже вошли — сразу в приложение.
  if (status === "loading") return <Splash />;
  if (status === "verification") return <Navigate to="/verify" replace />;
  if (status === "ready") return <Navigate to="/main" replace />;
  if (status === "noFamily") return <Navigate to="/main" replace />;

  const brand = (
    <div className={styles.brand}>
      <span className={styles.logo}>F<HolidayHat /></span>
      <span className={styles.brandName}>Famigo</span>
    </div>
  );

  return (
    <main className={styles.shell} data-mode={mode}>
      <section className={`${styles.pane} ${styles.loginPane}`} inert={mode !== "login"}>
        <Login />
      </section>

      <section className={`${styles.pane} ${styles.registerPane}`} inert={mode !== "register"}>
        {decorated && <div className={styles.registerBrand} aria-hidden="true">{brand}</div>}
        <Register />
      </section>

      <aside className={styles.panel} aria-hidden="true">
        <span className={styles.bigLetter}>F</span>
        {brand}
        <p className={styles.slogan}>{t("auth.slogan")}</p>
      </aside>
    </main>
  );
}
