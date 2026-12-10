package handlers

import (
	"context"
	"sync"
	"time"

	"github.com/gofiber/websocket/v2"
)

// Règle commune à toutes les sockets : **aucune goroutine ne touche la
// connexion après le retour du handler.** gofiber/websocket remet l'objet
// `*websocket.Conn` dans un pool dès ce retour (`releaseConn`) ; une goroutine
// encore en train d'y lire ou d'y écrire travaillerait alors sur la connexion
// d'un AUTRE utilisateur. Sur le canal masqué, c'est un message livré à la
// mauvaise personne. Trouvé par `go test -race` à la première exécution de la
// CI (TestWS_MessageRelayeALAutrePartie).

// delaiEcritureWS borne une écriture : sans échéance, un client qui ne lit
// plus bloquerait l'écrivain, et donc le handler qui l'attend, indéfiniment.
const delaiEcritureWS = 10 * time.Second

// surveillerFermeture lance la lecture qui ne sert qu'à détecter la fermeture
// côté client, et annule ctx quand elle survient. Elle rend la fonction à
// différer : elle ferme la socket (ce qui débloque la lecture en cours) puis
// attend la fin de la goroutine.
func surveillerFermeture(conn *websocket.Conn, annuler context.CancelFunc) (attendre func()) {
	fini := make(chan struct{})
	go func() {
		defer close(fini)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				annuler()
				return
			}
		}
	}()
	return func() {
		_ = conn.Close()
		<-fini
	}
}

// ecrivainWS sérialise les écritures : la bibliothèque WebSocket n'admet
// qu'un écrivain à la fois, et le canal masqué écrit depuis deux goroutines
// (le relais Redis et la boucle principale, qui ferme le canal).
type ecrivainWS struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (e *ecrivainWS) ecrire(typeMessage int, donnees []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.conn.SetWriteDeadline(time.Now().Add(delaiEcritureWS))
	return e.conn.WriteMessage(typeMessage, donnees)
}
