-- Numéro récupérable, chiffré (AES-256-GCM, clé hors base : CLE_TELEPHONE).
--
-- Jusqu'ici, la plateforme ne gardait que le hash du numéro : elle pouvait
-- retrouver un compte, mais ni appeler ni écrire à personne. Le livreur
-- arrivait donc devant la porte d'un destinataire sans canal pour le joindre,
-- et le SMS « en route » ne pouvait partir vers aucun numéro.
--
-- Décision du 09/12/2026 : le numéro est conservé, **jamais donné au
-- livreur**. Il ne sert qu'au relais d'appel et de SMS côté serveur
-- (util.DechiffrerTelephone) et n'apparaît dans aucune réponse d'API.
--
-- Le livreur en a besoin aussi : un appel masqué relie deux numéros, et la
-- plateforme doit connaître les deux bouts.
--
-- Colonne facultative : les lignes antérieures n'ont pas de numéro en clair à
-- chiffrer. Un destinataire la reçoit à sa prochaine commande ; un livreur
-- existant, quand la compagnie ressaisira son numéro.

ALTER TABLE destinataires ADD COLUMN IF NOT EXISTS telephone_chiffre BYTEA;
ALTER TABLE livreurs      ADD COLUMN IF NOT EXISTS telephone_chiffre BYTEA;

COMMENT ON COLUMN destinataires.telephone_chiffre IS
    'Numéro normalisé chiffré (util.ChiffrerTelephone). Jamais renvoyé par l''API.';
COMMENT ON COLUMN livreurs.telephone_chiffre IS
    'Numéro normalisé chiffré (util.ChiffrerTelephone). Jamais renvoyé par l''API.';
