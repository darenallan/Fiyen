// Icônes en SVG, mêmes tracés que le site (marketplace/web). Pas d'emoji :
// leur rendu varie d'un téléphone à l'autre et ils ne prennent pas la couleur.
import { View } from 'react-native';
import Svg, { Circle, Path } from 'react-native-svg';

import { couleurs } from './theme';

type Props = { taille?: number; couleur?: string };

function Icone({ taille = 24, couleur = couleurs.texte, children }: Props & { children: React.ReactNode }) {
  // Décoratives : masquées aux lecteurs d'écran (le libellé est porté par
  // le bouton). `aria-hidden` vaut pour iOS, Android et web.
  return (
    <View aria-hidden>
    <Svg
      width={taille}
      height={taille}
      viewBox="0 0 24 24"
      fill="none"
      stroke={couleur}
      strokeWidth={1.8}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </Svg>
    </View>
  );
}

export const IconeBoutique = (p: Props) => (
  <Icone {...p}>
    <Path d="M4 9.5 5.5 4h13L20 9.5" />
    <Path d="M4 9.5a2.7 2.7 0 0 0 5.3 0 2.7 2.7 0 0 0 5.4 0 2.7 2.7 0 0 0 5.3 0" />
    <Path d="M5.5 12v8h13v-8M10 20v-4.5h4V20" />
  </Icone>
);

export const IconeSac = (p: Props) => (
  <Icone {...p}>
    <Path d="M5 8h14l-1.2 11.2a2 2 0 0 1-2 1.8H8.2a2 2 0 0 1-2-1.8L5 8Z" />
    <Path d="M9 8V6.5a3 3 0 0 1 6 0V8" />
  </Icone>
);

export const IconeListe = (p: Props) => (
  <Icone {...p}>
    <Path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" />
  </Icone>
);

export const IconeLoupe = (p: Props) => (
  <Icone {...p}>
    <Circle cx="11" cy="11" r="6.5" />
    <Path d="m16 16 4 4" />
  </Icone>
);

export const IconeColis = (p: Props) => (
  <Icone {...p}>
    <Path d="M21 8 12 3 3 8v8l9 5 9-5Z" />
    <Path d="m3 8 9 5 9-5M12 13v8" />
  </Icone>
);

export const IconeMoto = (p: Props) => (
  <Icone {...p}>
    <Circle cx="5.5" cy="17.5" r="3.5" />
    <Circle cx="18.5" cy="17.5" r="3.5" />
    <Path d="M15 17.5h-6l-2.5-5H4M12 6h3l2 4M9 12.5 12 6" />
  </Icone>
);

export const IconeCheck = (p: Props) => (
  <Icone {...p}>
    <Path d="m5 12.5 4.5 4.5L19 7" />
  </Icone>
);

export const IconeRetour = (p: Props) => (
  <Icone {...p}>
    <Path d="M15 18 9 12l6-6" />
  </Icone>
);
