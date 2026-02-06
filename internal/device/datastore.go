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

func (ds *DataStore) CopyFrom(source *DataStore) {
	ds.mu.Lock()
	source.mu.RLock()
	defer ds.mu.Unlock()
	defer source.mu.RUnlock()

	ds.Data = make(map[string]interface{})
	for k, v := range source.Data {
		ds.Data[k] = v
	}
	ds.Modified = time.Now()
}

