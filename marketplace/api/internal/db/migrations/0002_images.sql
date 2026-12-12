-- Photos et logos, en base plutôt que sur le disque de l'API : chez Render
-- (comme chez la plupart des hébergeurs), le disque d'un service est effacé à
-- chaque déploiement et à chaque redémarrage. Les fichiers sont déjà
-- ré-encodés et légers (~80 Ko, ~25 Ko en vignette) : la base les tient sans
-- peine, et une sauvegarde de la base emporte enfin les photos avec elle.
CREATE TABLE images (
    fichier text PRIMARY KEY CHECK (fichier ~ '^[A-Za-z0-9_-]{1,64}\.jpg$'),
    octets  bytea NOT NULL CHECK (octet_length(octets) > 0),
    cree_le timestamptz NOT NULL DEFAULT now()
);
