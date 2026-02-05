package device

import (
	"sync"
	"time"
)

type DataStore struct {
	mu       sync.RWMutex
	Name     string
	Data     map[string]interface{}
	Modified time.Time
}

func NewDataStore(name string) *DataStore {
	return &DataStore{
		Name:     name,
		Data:     make(map[string]interface{}),
		Modified: time.Now(),
	}
}
