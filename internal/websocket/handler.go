package websocket

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/jposo/levelswap-server/internal/common"
	roomPackage "github.com/jposo/levelswap-server/internal/room"
)

type WSMessage struct {
	Action   string `json:"action"`
	RoomCode string `json:"roomCode"`
	Token    string `json:"token"`
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func NewHandler(manager *roomPackage.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println("upgrade error:", err)
			return
		}
		defer conn.Close()

		log.Println("Client connected from", r.RemoteAddr)

		for {
			messageType, message, err := conn.ReadMessage()
			if err != nil {
				log.Println("Read error or client disconnected:", err)
				break
			}

			log.Printf("Recieved: %s\n", message)

			data, err := common.ParseJSON[WSMessage](message)
			if err != nil {
				log.Println("decode error:", err)
			}

			var retMessage []byte
			switch data.Action {
			case "subscribe":
				room, exists := manager.GetRoom(data.RoomCode)
				if !exists {
					continue
				}

				player := room.GetPlayerByToken(data.Token)
				if player == nil {
					log.Printf("Player with token '%s' doesn't exist in room with code '%s'\n", data.Token, data.RoomCode)
					continue
				}
				player.SetConn(conn)

				defer func() {
					player.SetConn(nil)
					conn.Close()
					log.Printf("Player %s disconnected\n", player.Name)
					room.RemovePlayer(player)
					room.NotifyStateChange(roomPackage.PlayersUpdate)
				}()
			default:
				err = conn.WriteMessage(messageType, message)
				if err != nil {
					log.Println("write error:", err)
				}
			}
			err = conn.WriteMessage(messageType, retMessage)
			if err != nil {
				log.Println("write error:", err)
				break
			}
		}
	}
}
