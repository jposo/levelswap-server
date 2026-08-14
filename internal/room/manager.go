package room

import (
	"crypto/rand"
	"math/big"
	"strings"
	"sync"
)

const charset = "ACDEFHJKLMNPQRTUVXY3479"

func GenerateCode(length int) (string, error) {
	code := make([]byte, length)
	charsetLength := big.NewInt(int64(len(charset)))

	for i := range length {
		num, err := rand.Int(rand.Reader, charsetLength)
		if err != nil {
			return "", err
		}
		code[i] = charset[num.Int64()]
	}
	return string(code), nil
}

type Manager struct {
	mu    sync.RWMutex
	rooms map[string]*Room
}

func NewManager() *Manager {
	return &Manager{
		rooms: make(map[string]*Room),
	}
}

func (m *Manager) AddRoom(room *Room) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rooms[strings.ToUpper(room.Code)] = room
}

func (m *Manager) GetRoom(code string) (*Room, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, exists := m.rooms[strings.ToUpper(code)]
	return room, exists
}
