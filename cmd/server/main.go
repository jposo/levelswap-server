package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/jposo/levelswap-server/internal/room"
	"github.com/jposo/levelswap-server/internal/websocket"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", websocket.NewHandler(room.RoomManager))
	room.RegisterRoutes(mux)
	fmt.Println("Starting HTTP+WebSocket server on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
