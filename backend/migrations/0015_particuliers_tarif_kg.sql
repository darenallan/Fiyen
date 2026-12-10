-- Deux demandes du client, livrées ensemble parce qu'elles touchent la même
-- table de courses :
--
--   1. Un particulier peut demander un livreur lui-même, depuis le lien que sa
--      compagnie diffuse (WhatsApp, affiche, QR code).
--   2. Certains partenaires sont facturés au poids : la compagnie fixe, pour
--      chacun, un prix au kilo.
--
-- Ce que ça change à l'avertissement de CLAUDE.md (« ce n'est pas une
-- marketplace ») : rien. Le particulier commande chez **une** compagnie, celle
-- dont il a ouvert le lien ; il ne choisit pas entre plusieurs, et il n'y a
-- toujours ni catalogue ni panier.

-- ============================================================
-- Lien public de la compagnie
-- ============================================================
--
-- `code_public` est ce qui figure dans le lien : lisible (« fiyen-demo »),
-- parce qu'il s'imprime sur une affiche et se dicte au téléphone.
ALTER TABLE compagnies
    ADD COLUMN code_public TEXT,
    -- Refus par défaut : une compagnie qui n'a rien demandé ne doit pas se
    -- découvrir des commandes d'inconnus. Elle ouvre son lien depuis le
    -- dashboard, et peut le refermer à tout moment.
    ADD COLUMN accepte_particuliers BOOLEAN NOT NULL DEFAULT false;

-- Reprise de l'existant : code tiré du nom, accents retirés. Les homonymes
-- reçoivent un suffixe tiré de leur identifiant.
WITH bruts AS (
    SELECT id,
           trim(both '-' FROM regexp_replace(
               lower(translate(nom,
                   'àâäáãéèêëíìîïóòôöõúùûüçñÀÂÄÁÃÉÈÊËÍÌÎÏÓÒÔÖÕÚÙÛÜÇÑ',
                   'aaaaaeeeeiiiiooooouuuucnaaaaaeeeeiiiiooooouuuucn')),
               '[^a-z0-9]+', '-', 'g')) AS base,
           created_at
    FROM compagnies
), numerotes AS (
    SELECT id, CASE WHEN length(base) < 2 THEN 'compagnie' ELSE left(base, 40) END AS base,
           row_number() OVER (PARTITION BY base ORDER BY created_at, id) AS rang
    FROM bruts
)
UPDATE compagnies c
SET code_public = CASE WHEN n.rang = 1 THEN n.base
                       ELSE n.base || '-' || left(replace(c.id::text, '-', ''), 6) END
FROM numerotes n WHERE n.id = c.id;

ALTER TABLE compagnies ALTER COLUMN code_public SET NOT NULL;
-- Défaut aléatoire pour toute insertion qui ne le fournit pas (scripts, décors
-- de test) : l'inscription, elle, pose un code lisible tiré du nom.
ALTER TABLE compagnies ALTER COLUMN code_public
    SET DEFAULT 'c-' || left(md5(gen_random_uuid()::text), 10);
ALTER TABLE compagnies ADD CONSTRAINT compagnies_code_public_format
    CHECK (code_public ~ '^[a-z0-9][a-z0-9-]{1,59}$');
CREATE UNIQUE INDEX idx_compagnies_code_public ON compagnies (code_public);

-- ============================================================
-- Particuliers
-- ============================================================
--
-- Un particulier est un partenaire de type `particulier` : un compte principal
-- unique, sans collaborateur. Ce choix réutilise tel quel tout ce qui existe et
-- est testé pour les entreprises — commande, carnet, suivi, reçu, évènements,
-- annulation — au lieu d'en écrire une seconde copie qui divergerait.
ALTER TABLE partenaires
    ADD COLUMN type TEXT NOT NULL DEFAULT 'entreprise'
        CHECK (type IN ('entreprise', 'particulier'));

-- L'unicité du nom servait à distinguer deux entreprises dans une liste
-- déroulante. Deux particuliers peuvent légitimement s'appeler Awa Ouédraogo :
-- l'index ne porte plus que sur les entreprises.
DROP INDEX idx_partenaires_nom_par_compagnie;
CREATE UNIQUE INDEX idx_partenaires_nom_par_compagnie
    ON partenaires (compagnie_id, lower(nom)) WHERE type = 'entreprise';

-- ============================================================
-- Tarif au poids, par partenaire
-- ============================================================
--
-- Même règle que `baremes_livraison` : **immuable**. Changer le prix du kilo,
-- c'est publier une nouvelle ligne ; la table est son propre historique, et une
-- course dit toujours sous quel tarif elle a été facturée.
--
-- `prix_par_kg` nul signifie « retour au barème de la compagnie » : c'est
-- ainsi qu'on retire un partenaire de la facturation au poids sans effacer
-- l'historique.
CREATE TABLE tarifs_partenaires (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    partenaire_id UUID NOT NULL REFERENCES partenaires(id) ON DELETE CASCADE,
    -- Recopiée pour que le contrôle d'accès se fasse sans jointure, comme
    -- partout ailleurs dans le schéma.
    compagnie_id UUID NOT NULL REFERENCES compagnies(id) ON DELETE CASCADE,
    prix_par_kg INT CHECK (prix_par_kg IS NULL OR (prix_par_kg > 0 AND prix_par_kg <= 1000000)),
    devise TEXT NOT NULL DEFAULT 'XOF',
    motif TEXT,
    -- Auteur recopié sans clé étrangère, pour la même raison que le barème :
    -- un ON DELETE SET NULL serait un UPDATE, que le trigger refuserait.
    auteur_id UUID,
    auteur_role TEXT,
    -- clock_timestamp() et non now() : now() est figé pour toute la
    -- transaction, et deux versions publiées dans la même auraient la même
    -- date — « la dernière » se départagerait alors sur un UUID aléatoire.
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX idx_tarifs_partenaires ON tarifs_partenaires (partenaire_id, created_at DESC);

CREATE TRIGGER tarifs_partenaires_immuables
    BEFORE UPDATE ON tarifs_partenaires
    FOR EACH ROW EXECUTE FUNCTION refuser_modification_journal();

-- ============================================================
-- Poids et prix sur la course
-- ============================================================
ALTER TABLE courses
    -- Ce que l'expéditeur a annoncé. Facultatif hors facturation au poids :
    -- il renseigne quand même le livreur (un sac de 25 kg ne part pas à moto).
    ADD COLUMN poids_declare_kg NUMERIC(8, 2) CHECK (poids_declare_kg IS NULL OR poids_declare_kg > 0),
    -- Ce qu'on a réellement pesé au retrait. Nul tant que personne n'a corrigé.
    ADD COLUMN poids_constate_kg NUMERIC(8, 2) CHECK (poids_constate_kg IS NULL OR poids_constate_kg > 0),
    -- Le prix du kilo **figé** à la commande. Le relire dans
    -- `tarifs_partenaires` au moment d'une correction appliquerait un tarif
    -- publié après coup à une course déjà annoncée.
    ADD COLUMN prix_par_kg INT,
    ADD COLUMN tarif_partenaire_id UUID REFERENCES tarifs_partenaires(id) ON DELETE SET NULL,
    -- Le prix après correction du poids. `prix_estime` reste ce qui a été
    -- annoncé : l'écart entre les deux est précisément ce que la facture doit
    -- pouvoir montrer.
    ADD COLUMN prix_final INT;
