import { t } from "../i18n";

export const kinds = ["apartment", "house", "dacha", "other"].map((value) => ({
  value,
  get label() {
    return t(`homeKinds.${value}`);
  },
}));

export function homeOf(homes, memberId) {
  return homes.find((h) => h.residents.includes(memberId));
}

const icons = { apartment: "apartment", house: "home", dacha: "cottage", other: "pin" };

export function homeIcon(kind) {
  return icons[kind] ?? icons.other;
}

export function homeStyle() {
  return {
    background: "linear-gradient(145deg, color-mix(in srgb, var(--home-cover) 66%, white), var(--home-cover))",
    color: "#182016",
  };
}
