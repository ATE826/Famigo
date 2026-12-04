import {useTheme} from "../../store/ThemeContext";
import {PALETTES} from "../../store/palettes";
import {t} from "../../i18n";
import styles from "./PalettePicker.module.css";
export default function PalettePicker(){
 const {palette,setPalette}=useTheme();
 return <fieldset className={styles.field}><legend>{t("colorThemes.label")}</legend><div className={styles.options}>
 {PALETTES.map(p=><label key={p.id} className={styles.option}>
 <input type="radio" name="app-palette" value={p.id} checked={palette===p.id} onChange={()=>setPalette(p.id)}/>
 <span className={styles.choice}><span className={styles.preview} aria-hidden="true" style={{"--sample-light":p.light,"--sample-dark":p.dark,"--sample-primary":p.color,"--sample-secondary":p.secondary,"--sample-accent":p.accent,"--night-primary":p.darkPrimary??p.color,"--night-secondary":p.darkSecondary??p.secondary,"--night-accent":p.darkAccent??p.accent}}><span><i/><i/><i/></span><span><i/><i/><i/></span></span><span className={styles.name}>{t(`colorThemes.${p.id}`)}</span></span>
 </label>)}
 </div></fieldset>;
}
