package room

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Status string

const (
	WaitingToStart Status = "waitingToStart"
	PlayingRound   Status = "playingRound"
	RoundEnded     Status = "roundEnded"
	GameEnded      Status = "gameEnded"
)

type Player struct {
	Name  string `json:"name"`
	Token string `json:"-"`
	Conn  *websocket.Conn
}

func NewPlayer(name, token string) *Player {
	return &Player{
		Name:  name,
		Token: token,
	}
}

func (p *Player) SetConn(conn *websocket.Conn) {
	p.Conn = conn
}

type ChainLink struct {
	Player *Player `json:"player"`
	Data   string  `json:"data"`
}

type Room struct {
	mu             sync.RWMutex
	ID             uuid.UUID              `json:"-"`
	Code           string                 `json:"code"`
	HostToken      string                 `json:"-"`
	Players        []*Player              `json:"players"`
	MaxPlayers     int                    `json:"-"`
	Status         Status                 `json:"status"`
	CurrentRound   int                    `json:"currentRound"`
	TotalRounds    int                    `json:"totalRound"`
	RoundTimeLimit time.Duration          `json:"roundTimeLimit"`
	Chains         map[string][]ChainLink `json:"chains"`
	RoundStartedAt time.Time              `json:"roundStartedAt"`
	CreatedAt      time.Time              `json:"-"`
	LastActivityAt time.Time              `json:"lastActivityAt"`
}

func NewRoom(code string, maxPlayers int) *Room {
	now := time.Now()
	return &Room{
		ID:             uuid.New(),
		Code:           code,
		MaxPlayers:     maxPlayers,
		Chains:         make(map[string][]ChainLink),
		CreatedAt:      now,
		LastActivityAt: now,
	}
}

func (r *Room) AddPlayer(player *Player) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.Players) >= r.MaxPlayers {
		return fmt.Errorf("can not add player; max amount of players reached")
	}
	r.Players = append(r.Players, player)
	if len(r.Players) == 1 {
		r.HostToken = player.Token
	}
	r.Chains[player.Name] = []ChainLink{}
	return nil
}

// Update LastActivityAt to current time
func (r *Room) Poke() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.LastActivityAt = time.Now()
}

func (r *Room) Advance() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.CurrentRound < r.TotalRounds {
		r.RoundStartedAt = time.Now()
		r.Status = PlayingRound
		r.CurrentRound++
	}
}

func (r *Room) EndsIn() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.RoundStartedAt.Add(r.RoundTimeLimit)
}

func (r *Room) HasPlayerName(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	needle := strings.TrimSpace(strings.ToLower(name))
	for _, p := range r.Players {
		thread := strings.TrimSpace(strings.ToLower(p.Name))
		if thread == needle {
			return true
		}
	}
	return false
}

func (r *Room) GetPlayerIndex(player *Player) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for index, p := range r.Players {
		if p == player {
			return index
		}
	}
	return -1
}

func (r *Room) GetPlayerByToken(token string) *Player {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.Players {
		if p.Token == token {
			return p
		}
	}
	return nil
}

func (r *Room) GetPlayerByName(name string) *Player {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.Players {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func (r *Room) GetPlayerNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var playerNames []string
	for _, p := range r.Players {
		playerNames = append(playerNames, p.Name)
	}
	return playerNames
}

func (r *Room) AddChainLink(chainStarter *Player, link ChainLink) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Chains[chainStarter.Name] = append(r.Chains[chainStarter.Name], link)
}

func (r *Room) HasEveryoneSubmitted() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, c := range r.Chains {
		if len(c) < r.CurrentRound {
			return false
		}
	}
	return true
}

func (r *Room) HasGameEnded() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.CurrentRound+1 > r.TotalRounds
}

type BroadcastMessage struct {
	Type     string   `json:"type"`
	RoomCode string   `json:"roomCode"`
	Players  []string `json:"players"`
}

func (r *Room) NotifyStateChange() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// get player names
	var playerNames []string
	for _, p := range r.Players {
		playerNames = append(playerNames, p.Name)
	}

	payload := BroadcastMessage{
		Type:     "playersUpdate",
		RoomCode: r.Code,
		Players:  playerNames,
	}
	json, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	for _, p := range r.Players {
		if p.Conn != nil {
			err = p.Conn.WriteMessage(websocket.TextMessage, json)
			if err != nil {
				log.Println("Write error or client disconnected:", err)
			}
		}
	}
	return nil
}
