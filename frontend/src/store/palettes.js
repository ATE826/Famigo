export const PALETTE_KEY="famigo-palette-v1";
export const PALETTES=[
  {
    "id": "famigo",
    "light": "#F5F3EE",
    "dark": "#151713",
    "color": "#667A55",
    "secondary": "#4C5E3E",
    "accent": "#D38A62"
  },
  {
    "id": "ocean",
    "light": "#F0F5F8",
    "dark": "#121C23",
    "color": "#07577A",
    "secondary": "#137461",
    "accent": "#6CDDD1",
    "darkPrimary": "#12688D",
    "darkSecondary": "#267B6B",
    "darkAccent": "#58CFC4"
  },
  {
    "id": "lavender",
    "light": "#F6F2F8",
    "dark": "#1C1722",
    "color": "#74386C",
    "secondary": "#466A58",
    "accent": "#E9A4BD",
    "darkPrimary": "#804575",
    "darkSecondary": "#577861",
    "darkAccent": "#F1B6CC"
  },
  {
    "id": "terra",
    "light": "#FAF2EB",
    "dark": "#241A16",
    "color": "#A33E25",
    "secondary": "#546A38",
    "accent": "#F1B84D",
    "darkPrimary": "#AD472E",
    "darkSecondary": "#607445",
    "darkAccent": "#EBAA41"
  },
  {
    "id": "graphite",
    "light": "#F2F3F5",
    "dark": "#181B1F",
    "color": "#303336",
    "secondary": "#546349",
    "accent": "#C3E868",
    "darkPrimary": "#42464A",
    "darkSecondary": "#626E54",
    "darkAccent": "#C9F16B"
  }
];
export function readPalette(){try{const saved=localStorage.getItem(PALETTE_KEY);return PALETTES.some(p=>p.id===saved)?saved:"famigo";}catch{return "famigo";}}
