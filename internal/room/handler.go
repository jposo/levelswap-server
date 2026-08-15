package room

import (
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jposo/levelswap-server/internal/common"
)

func generateToken() string {
	id := uuid.New()
	return hex.EncodeToString(id[:])
}

var RoomManager = NewManager()

func RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/create", CreateRoomHandler)
	mux.HandleFunc("/join", JoinRoomHandler)
	mux.HandleFunc("/start", StartGameHandler)
	mux.HandleFunc("/submit", SubmitRoundHandler)
}

type RoomResponse struct {
	RoomCode     string   `json:"roomCode"`
	Players      []string `json:"players"`
	CurrentRound int      `json:"currentRound,omitempty"`
	EndsIn       int64    `json:"roundEndsIn,omitempty"`
	PlayerToken  string   `json:"token"`
	IsHost       bool     `json:"isHost"`
}

func buildResponse(room *Room, requester *Player) RoomResponse {
	return RoomResponse{
		RoomCode:     room.Code,
		Players:      room.GetPlayerNames(),
		CurrentRound: room.CurrentRound,
		EndsIn:       room.EndsIn().Unix(),
		PlayerToken:  requester.Token,
		IsHost:       room.HostToken == requester.Token,
	}
}

type CreateRoomRequest struct {
	Player string `json:"player"`
}

func CreateRoomHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		common.WriteJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	req, err := common.DecodeJSON[CreateRoomRequest](w, r, 1024)
	if err != nil {
		common.WriteJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Player) == "" {
		common.WriteJSONError(w, "no player name found", http.StatusBadRequest)
		return
	}

	code, err := GenerateCode(5)
	if err != nil {
		common.WriteJSONError(w, "unable to create code", http.StatusInternalServerError)
		return
	}

	room := NewRoom(code, 4)
	token := generateToken()
	host := NewPlayer(req.Player, token)

	room.AddPlayer(host)
	RoomManager.AddRoom(room)

	common.WriteJSON(w, buildResponse(room, host), http.StatusCreated)
}

type JoinRoomRequest struct {
	Player   string `json:"player"`
	RoomCode string `json:"roomCode"`
}

func JoinRoomHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		common.WriteJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	req, err := common.DecodeJSON[JoinRoomRequest](w, r, 1024)
	if err != nil {
		common.WriteJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Player) == "" {
		common.WriteJSONError(w, "no player name found", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.RoomCode) == "" {
		common.WriteJSONError(w, "no room code found", http.StatusBadRequest)
		return
	}

	room, exists := RoomManager.GetRoom(req.RoomCode)

	if !exists {
		common.WriteJSONError(w, "room does not exist", http.StatusNotFound)
		return
	}

	var token string
	var player *Player
	existing := room.GetPlayerByName(req.Player)
	if existing != nil {
		token = existing.Token
	} else {
		token = generateToken()
		player = NewPlayer(req.Player, token)
		room.AddPlayer(player)
	}

	room.Poke()

	common.WriteJSON(w, buildResponse(room, player), http.StatusOK)

	room.NotifyStateChange(PlayersUpdate)
}

type StartGameRequest struct {
	Token          string `json:"token"`
	RoomCode       string `json:"roomCode"`
	RoundTimeLimit int    `json:"roundTimeLimit"`
}

func StartGameHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		common.WriteJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	req, err := common.DecodeJSON[StartGameRequest](w, r, 1024)
	if err != nil {
		common.WriteJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.RoomCode) == "" {
		common.WriteJSONError(w, "no room code found", http.StatusBadRequest)
		return
	}

	room, exists := RoomManager.GetRoom(req.RoomCode)

	if !exists {
		common.WriteJSONError(w, "room does not exist", http.StatusNotFound)
		return
	}

	if room.HostToken != req.Token {
		common.WriteJSONError(w, "only host can start game", http.StatusUnauthorized)
		return
	}

	roundTimeLimit := time.Duration(req.RoundTimeLimit) * time.Second
	if roundTimeLimit == 0 {
		roundTimeLimit = 3 * time.Minute
	}

	room.Poke()
	room.TotalRounds = len(room.Players)
	room.RoundTimeLimit = roundTimeLimit
	room.Advance()

	res := buildResponse(room, room.GetPlayerByToken(req.Token))

	common.WriteJSON(w, res, http.StatusCreated)

	room.NotifyStateChange(StatusUpdate)
}

type SubmitRoundRequest struct {
	Token       string `json:"token"`
	RoomCode    string `json:"roomCode"`
	LevelString string `json:"levelString"`
}

type SubmitResponse struct {
	RoomCode        string                 `json:"roomCode"`
	GameEnded       bool                   `json:"gameEnded"`
	CurrentRound    int                    `json:"currentRound"`
	FinalChains     map[string][]ChainLink `json:"finalChains,omitempty"`
	NextLevelString string                 `json:"nextLevelString,omitempty"`
	EndsIn          int64                  `json:"roundEndsIn"`
}

func SubmitRoundHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		common.WriteJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	req, err := common.DecodeJSON[SubmitRoundRequest](w, r, 8192)
	if err != nil {
		common.WriteJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.RoomCode) == "" {
		common.WriteJSONError(w, "no room code found", http.StatusBadRequest)
		return
	}

	room, exists := RoomManager.GetRoom(req.RoomCode)

	if !exists {
		common.WriteJSONError(w, "room does not exist", http.StatusNotFound)
		return
	}

	room.Poke()

	submitter := room.GetPlayerByToken(req.Token)
	if submitter == nil {
		common.WriteJSONError(w, "unknown player", http.StatusUnauthorized)
		return
	}

	link := ChainLink{Player: submitter, Data: req.LevelString}

	submitterIndex := room.GetPlayerIndex(submitter)
	if submitterIndex == -1 {
		common.WriteJSONError(w, "unknown player", http.StatusUnauthorized)
		return
	}

	firstLinkPlayerIndex := (submitterIndex + room.CurrentRound - 1) % room.TotalRounds
	firstLinkPlayer := room.Players[firstLinkPlayerIndex]

	room.AddChainLink(firstLinkPlayer, link)

	var nextLevelString string
	var finalChains map[string][]ChainLink
	if !room.HasGameEnded() {
		if room.HasEveryoneSubmitted() {
			nextLinkPlayerIndex := (submitterIndex + 1) % room.TotalRounds
			nextLinkPlayer := room.Players[nextLinkPlayerIndex]
			nextLink := room.Chains[nextLinkPlayer.Name][room.CurrentRound]
			nextLevelString = nextLink.Data
			room.Advance()
		} else {
			room.Status = RoundEnded
		}
	} else {
		finalChains = room.Chains
		room.Status = GameEnded
	}

	res := SubmitResponse{
		RoomCode:        room.Code,
		GameEnded:       room.HasGameEnded(),
		CurrentRound:    room.CurrentRound,
		FinalChains:     finalChains,
		NextLevelString: nextLevelString,
		EndsIn:          room.EndsIn().Unix(),
	}

	common.WriteJSON(w, res, http.StatusOK)
}
