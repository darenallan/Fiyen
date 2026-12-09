import { useEffect, useRef, useState, type FormEvent } from 'react';

/**
 * Demande le motif d'une annulation ou d'un échec de livraison.
 *
 * Le motif est exigé côté serveur : une course close sans raison ne dit rien
 * au partenaire qui attend son colis. Les motifs courants sont proposés en un
 * clic — au téléphone avec un livreur, l'opérateur n'a pas le temps de rédiger
 * — mais le texte reste libre et modifiable.
 */
export function DialogueMotif({
  titre,
  explication,
  motifsCourants,
  libelleConfirmer,
  onConfirmer,
  onFermer,
}: {
  titre: string;
  explication: string;
  motifsCourants: string[];
  libelleConfirmer: string;
  onConfirmer: (motif: string) => Promise<void>;
  onFermer: () => void;
}) {
  const boite = useRef<HTMLDialogElement>(null);
  const [motif, setMotif] = useState('');
  const [envoi, setEnvoi] = useState(false);
  const [erreur, setErreur] = useState<string | null>(null);

  // Comme le reçu : `showModal()` pose le focus, ferme sur Échap et rend le
  // reste de la page inerte.
  useEffect(() => {
    boite.current?.showModal();
  }, []);

  async function soumettre(e: FormEvent) {
    e.preventDefault();
    if (!motif.trim()) return;
    setEnvoi(true);
    setErreur(null);
    try {
      await onConfirmer(motif.trim());
      boite.current?.close();
    } catch (err) {
      setErreur(err instanceof Error ? err.message : 'Action impossible');
    } finally {
      setEnvoi(false);
    }
  }

  return (
    <dialog ref={boite} className="panneau-recu dialogue-motif" onClose={onFermer}>
      <form onSubmit={soumettre}>
        <h2>{titre}</h2>
        <p className="muted-inline">{explication}</p>

        <div className="motifs-courants" role="group" aria-label="Motifs courants">
          {motifsCourants.map((m) => (
            <button
              key={m}
              type="button"
              className={`secondaire ${motif === m ? 'choisi' : ''}`}
              aria-pressed={motif === m}
              onClick={() => setMotif(m)}
            >
              {m}
            </button>
          ))}
        </div>

        <label>
          Motif
          <textarea
            value={motif}
            onChange={(e) => setMotif(e.target.value)}
            maxLength={300}
            rows={3}
            required
          />
        </label>

        {erreur && <p className="erreur">{erreur}</p>}

        <div className="barre-recu">
          <button type="button" className="secondaire" onClick={() => boite.current?.close()}>
            Retour
          </button>
          <button type="submit" disabled={envoi || !motif.trim()}>
            {envoi ? 'Envoi…' : libelleConfirmer}
          </button>
        </div>
      </form>
    </dialog>
  );
}
