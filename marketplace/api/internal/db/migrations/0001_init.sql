-- Toolé — module marketplace, adossé au service de livraison Toolé.
-- Base séparée de celle de la livraison : La marketplace est cliente du service de livraison
-- (un compte partenaire), pas une extension de son schéma.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE boutiques (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nom          text NOT NULL CHECK (length(nom) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '' CHECK (length(description) <= 600),
    logo         text,                       -- nom de fichier généré, jamais celui de l'envoi
    -- Le point de retrait de chaque course de livraison. L'adresse est verbale (à
    -- Ouagadougou c'est elle qui sert), le point GPS donne le prix.
    adresse      text NOT NULL CHECK (length(adresse) BETWEEN 1 AND 300),
    repere       text NOT NULL DEFAULT '' CHECK (length(repere) <= 300),
    latitude     double precision CHECK (latitude BETWEEN -90 AND 90),
    longitude    double precision CHECK (longitude BETWEEN -180 AND 180),
    zone         text NOT NULL DEFAULT '' CHECK (length(zone) <= 80),
    active       boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE articles (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    boutique_id   uuid NOT NULL REFERENCES boutiques(id) ON DELETE CASCADE,
    nom           text NOT NULL CHECK (length(nom) BETWEEN 1 AND 120),
    description   text NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
    -- FCFA entiers : le franc CFA n'a pas de subdivision en usage.
    prix          integer NOT NULL CHECK (prix > 0 AND prix <= 10000000),
    disponible    boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX articles_boutique ON articles (boutique_id);

CREATE TABLE photos_articles (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    article_id  uuid NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    fichier     text NOT NULL,
    ordre       integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX photos_article ON photos_articles (article_id, ordre);

-- Quartiers : un point central par quartier, pour donner un prix à
-- l'acheteur qui ne partage pas sa position. Le prix lui-même vient du
-- barème de livraison, jamais d'ici : deux tables de prix finiraient par diverger.
CREATE TABLE quartiers (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nom        text NOT NULL UNIQUE CHECK (length(nom) BETWEEN 1 AND 80),
    latitude   double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude  double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    actif      boolean NOT NULL DEFAULT true
);

CREATE TABLE compteurs (
    nom    text PRIMARY KEY,
    valeur bigint NOT NULL
);
INSERT INTO compteurs (nom, valeur) VALUES ('commandes', 1000);

CREATE TABLE commandes (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code                 text NOT NULL UNIQUE,          -- TL-1042, se dicte au téléphone
    jeton_suivi          text NOT NULL UNIQUE,          -- 128 bits, ouvre la page de suivi
    boutique_id          uuid NOT NULL REFERENCES boutiques(id),
    acheteur_nom         text NOT NULL CHECK (length(acheteur_nom) BETWEEN 1 AND 120),
    -- Le numéro n'est jamais renvoyé par une route publique. Haché pour la
    -- recherche, chiffré pour l'admin (et pour la transmission à la livraison).
    telephone_hash       text NOT NULL,
    telephone_chiffre    bytea NOT NULL,
    adresse              text NOT NULL CHECK (length(adresse) BETWEEN 1 AND 300),
    repere               text NOT NULL DEFAULT '' CHECK (length(repere) <= 300),
    quartier_id          uuid REFERENCES quartiers(id),
    latitude             double precision CHECK (latitude BETWEEN -90 AND 90),
    longitude            double precision CHECK (longitude BETWEEN -180 AND 180),
    note                 text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    sous_total           integer NOT NULL CHECK (sous_total > 0),
    frais_livraison      integer NOT NULL CHECK (frais_livraison >= 0),
    total                integer NOT NULL CHECK (total = sous_total + frais_livraison),
    -- recue → transmise (course de livraison créée) ; puis les statuts la livraison.
    statut               text NOT NULL DEFAULT 'recue',
    course_id      uuid,
    course_numero         text,
    course_statut         text,
    url_suivi_direct      text,
    transmission_erreur  text,
    transmission_essais  integer NOT NULL DEFAULT 0,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX commandes_recentes ON commandes (created_at DESC);
CREATE INDEX commandes_a_transmettre ON commandes (created_at) WHERE course_id IS NULL;

CREATE TABLE lignes_commande (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    commande_id   uuid NOT NULL REFERENCES commandes(id) ON DELETE CASCADE,
    article_id    uuid NOT NULL REFERENCES articles(id),
    -- Recopiés : un prix modifié demain ne doit pas réécrire une commande d'hier.
    nom           text NOT NULL,
    prix_unitaire integer NOT NULL CHECK (prix_unitaire > 0),
    quantite      integer NOT NULL CHECK (quantite BETWEEN 1 AND 99)
);

-- Rôle « boutique » prévu (avec boutique_id), seul « admin » se connecte en V1.
CREATE TABLE comptes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    identifiant   text NOT NULL UNIQUE,
    nom           text NOT NULL,
    mot_de_passe  text NOT NULL,                    -- bcrypt
    role          text NOT NULL CHECK (role IN ('admin', 'boutique')),
    boutique_id   uuid REFERENCES boutiques(id),
    CHECK ((role = 'boutique') = (boutique_id IS NOT NULL)),
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Jeton opaque haché (SHA-256). Un JWT ne se révoque pas ; une session admin
-- doit pouvoir l'être (téléphone perdu pendant la démo, par exemple).
CREATE TABLE sessions (
    jeton_hash  text PRIMARY KEY,
    compte_id   uuid NOT NULL REFERENCES comptes(id) ON DELETE CASCADE,
    expire_le   timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
