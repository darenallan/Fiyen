-- Cycle de vie complet d'une course (J6-J7).
--
-- 1. Nouveau statut terminal `echec_livraison` : le livreur est arrivé (ou a
--    tenté), la remise n'a pas eu lieu. Distinct de `annulee`, qui veut dire
--    « on renonce » et peut arriver avant tout déplacement. Les confondre
--    ferait compter un destinataire absent comme une annulation du client.
--
-- 2. `motif_cloture` : pourquoi une course s'est close sans livraison
--    (annulation par la compagnie, échec). Le journal le porte aussi, dans ses
--    détails ; la colonne évite de le rechercher dans le journal pour chaque
--    ligne d'une liste. Nul pour une course livrée ou encore en cours.

ALTER TABLE courses DROP CONSTRAINT IF EXISTS courses_statut_check;
ALTER TABLE courses ADD CONSTRAINT courses_statut_check CHECK (
    statut IN ('en_attente', 'assignee', 'recuperee', 'en_route', 'livree', 'annulee', 'echec_livraison')
);

ALTER TABLE courses ADD COLUMN IF NOT EXISTS motif_cloture TEXT;

COMMENT ON COLUMN courses.motif_cloture IS
    'Motif d''une annulation par la compagnie ou d''un échec de livraison. Jamais affiché sur les pages publiques (lien transférable).';
