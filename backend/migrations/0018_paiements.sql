-- Paiement mobile money d'une course (décision du 09/12 : pas de cash).
--
-- Une ligne par **tentative**, pas par course : un client qui abandonne la page
-- de l'agrégateur puis recommence fait deux tentatives, et la première doit
-- rester lisible — c'est elle qu'on retrouve quand il dit « j'ai payé ».
--
-- Le montant est **recopié** de la course au moment de l'initiation. Il est
-- comparé à celui que l'agrégateur dit avoir encaissé : un écart ne marque pas
-- la course réglée, il la met en anomalie pour qu'un humain tranche.

CREATE TABLE paiements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    -- Recopiée pour que le contrôle d'accès se fasse sans jointure, comme
    -- partout ailleurs dans le schéma.
    compagnie_id UUID NOT NULL REFERENCES compagnies(id) ON DELETE CASCADE,

    -- Notre identifiant de transaction, celui qu'on transmet à l'agrégateur
    -- et qu'il nous renvoie. Alphanumérique seulement : chaque agrégateur a
    -- ses propres restrictions de caractères, celle-ci les satisfait toutes.
    reference TEXT NOT NULL UNIQUE CHECK (reference ~ '^[A-Z0-9]{8,40}$'),
    agregateur TEXT NOT NULL,

    montant INT NOT NULL CHECK (montant > 0),
    devise TEXT NOT NULL DEFAULT 'XOF',

    --   en_attente : la page de paiement est ouverte, rien n'est encaissé ;
    --   reussi     : l'agrégateur confirme, au bon montant ;
    --   echoue     : refusé par l'opérateur, ou l'agrégateur n'a pas répondu ;
    --   expire     : resté sans issue au-delà du délai — rattrapable si une
    --                confirmation tardive arrive ;
    --   anomalie   : encaissé, mais pas comme prévu (montant, devise, double
    --                paiement). À régler à la main, jamais en silence.
    statut TEXT NOT NULL DEFAULT 'en_attente'
        CHECK (statut IN ('en_attente', 'reussi', 'echoue', 'expire', 'anomalie')),

    url_paiement TEXT,
    -- Ce que l'agrégateur rapporte une fois l'issue connue : l'opérateur
    -- (Orange, Moov…) et la référence côté opérateur, celle qui figure sur le
    -- SMS de confirmation du payeur. C'est elle qu'on lui demandera en cas de
    -- litige.
    operateur TEXT,
    reference_operateur TEXT,
    -- Pourquoi un paiement est en échec ou en anomalie, en clair.
    motif TEXT,

    -- Qui a lancé le paiement. Recopié, sans clé étrangère : comme le journal,
    -- une trace financière ne disparaît pas avec un compte.
    initie_par UUID,
    initie_par_role TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    issue_le TIMESTAMPTZ
);

CREATE INDEX idx_paiements_course ON paiements (course_id, created_at DESC);
CREATE INDEX idx_paiements_en_attente ON paiements (created_at) WHERE statut = 'en_attente';

-- Une seule tentative ouverte par course : deux clics sur « Payer » ne doivent
-- pas ouvrir deux pages, dont le client pourrait payer les deux.
CREATE UNIQUE INDEX idx_paiements_un_en_attente
    ON paiements (course_id) WHERE statut = 'en_attente';
-- Et un seul paiement réussi. Un second encaissement est une anomalie, pas
-- une ligne de plus.
CREATE UNIQUE INDEX idx_paiements_un_reussi
    ON paiements (course_id) WHERE statut = 'reussi';

-- **Une issue ne se réécrit pas.** Un paiement ne change d'état qu'en partant
-- d'`en_attente`, ou d'`expire` quand la confirmation arrive en retard (le
-- client a payé à la dernière seconde : son argent est encaissé, le nier
-- serait pire). Le montant, la référence et la course ne bougent jamais.
CREATE OR REPLACE FUNCTION proteger_paiement()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.statut NOT IN ('en_attente', 'expire') THEN
        RAISE EXCEPTION 'paiement % : l''issue % est définitive', OLD.reference, OLD.statut;
    END IF;
    IF NEW.montant <> OLD.montant OR NEW.devise <> OLD.devise
       OR NEW.reference <> OLD.reference OR NEW.course_id <> OLD.course_id
       OR NEW.compagnie_id <> OLD.compagnie_id OR NEW.agregateur <> OLD.agregateur THEN
        RAISE EXCEPTION 'paiement % : montant, référence et course sont figés', OLD.reference;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER paiements_proteges
    BEFORE UPDATE ON paiements
    FOR EACH ROW EXECUTE FUNCTION proteger_paiement();
