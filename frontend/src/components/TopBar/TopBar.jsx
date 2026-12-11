import { Link } from "react-router-dom";
import Avatar from "../Avatar/Avatar";
import Icon from "../Icon/Icon";
import SosButton from "../SosButton/SosButton";
import { useData } from "../../store/DataContext";
import { homeOf } from "../../utils/homes";
import styles from "./TopBar.module.css";
import { t } from "../../i18n";

export default function TopBar() {
  const { members, homes, currentUserId, unreadNotifications } = useData();
  const me = members.find((m) => m.id === currentUserId);
  const myHome = homeOf(homes, currentUserId);

  return (
    <header className={styles.bar} data-app-topbar>
      {myHome && (
        <Link to={`/more/home/${myHome.id}`} className={styles.home}>
          <Icon name="home" size={16} strokeWidth={1.8} />
          <span>{t("common.nowAt", { name: myHome.name })}</span>
        </Link>
      )}
      <SosButton />
      <Link to="/notifications" className={styles.bell} aria-label={t("nav.notifications")}>
        <Icon name="bell" size={20} strokeWidth={1.8} />
        {unreadNotifications > 0 && (
          <span className={styles.badge}>{unreadNotifications > 9 ? "9+" : unreadNotifications}</span>
        )}
      </Link>
      <Link to="/profile" className={styles.profile}>
        <Avatar userId={me?.id} letter={me?.letter ?? ""} tone={me?.tone} photo={me?.photo} size={40} festive />
        {me?.name}
      </Link>
    </header>
  );
}
