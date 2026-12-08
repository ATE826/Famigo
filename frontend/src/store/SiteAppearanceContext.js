import { createContext, useContext } from "react";

export const SiteAppearanceContext = createContext({ newYear: false, decorated: false });

export function useSiteAppearance() {
  return useContext(SiteAppearanceContext);
}
