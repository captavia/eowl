package main

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlhttp"
)

// KVStore is a lightweight thread-safe singleton stand-in for a production client
// such as *redis.Client or *sql.DB, keeping this example zero-dependency.
type KVStore struct {
	mu   sync.RWMutex
	data map[string]string
}

func NewKVStore() *KVStore {
	return &KVStore{data: make(map[string]string)}
}

func (s *KVStore) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[key]
	return v, ok
}

func (s *KVStore) Set(key, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = val
}

type AppDeps struct {
	KV *KVStore
}

// KV is a custom eowl.Extractor that extracts a singleton dependency (e.g. Redis/SQL client)
// from Engine's single shared state via eowl.State[*AppDeps].
type KV struct {
	Client *KVStore
}

func (k *KV) Extract(ctx eowl.Context, eng *eowl.Engine) error {
	var st eowl.State[*AppDeps]
	if err := st.Extract(ctx, eng); err != nil {
		return err
	}
	if st.Data.KV == nil {
		return &eowl.ExtractError{
			Status: http.StatusInternalServerError,
			Source: "kv",
			Err:    eowl.ErrStateNotConfigured,
		}
	}
	k.Client = st.Data.KV
	return nil
}

type KVPath struct {
	Key string `path:"key"`
}

func (p *KVPath) Validate() error {
	if strings.TrimSpace(p.Key) == "" {
		return errors.New("key is required")
	}
	return nil
}

type KVValue struct {
	Value string `json:"value"`
}

func (v *KVValue) Validate() error {
	if strings.TrimSpace(v.Value) == "" {
		return errors.New("value is required")
	}
	return nil
}

type KVResp struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func newRouter(store *KVStore) http.Handler {
	mux := http.NewServeMux()
	eng := eowl.New(eowl.WithState(&AppDeps{KV: store}))

	mux.HandleFunc("PUT /kv/{key}", eowlhttp.Wrap3(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[KVPath], body *eowl.JSON[KVValue], kv *KV) (KVResp, error) {
		kv.Client.Set(p.Data.Key, body.Data.Value)
		return KVResp{
			Key:   p.Data.Key,
			Value: body.Data.Value,
		}, nil
	}))

	mux.HandleFunc("GET /kv/{key}", eowlhttp.Wrap2(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[KVPath], kv *KV) (KVResp, error) {
		val, ok := kv.Client.Get(p.Data.Key)
		if !ok {
			return KVResp{}, eowl.NewStatusError(http.StatusNotFound, errors.New("key not found"))
		}
		return KVResp{
			Key:   p.Data.Key,
			Value: val,
		}, nil
	}))

	return mux
}

func main() {
	if err := http.ListenAndServe(":8080", newRouter(NewKVStore())); err != nil {
		log.Fatal(err)
	}
}
