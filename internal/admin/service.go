package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/lifecycle"
	"github.com/guionardo/deploy-agent/internal/release"
	"github.com/guionardo/deploy-agent/internal/setupstore"
)

// Service is the setup-scoped administrative boundary. Mutations are
// serialized for all clients using this service instance.
type Service struct {
	setupPath string
	mu        sync.Mutex
}

func New(setupPath string) *Service { return &Service{setupPath: setupPath} }

type Status struct {
	Candidate     string `json:"candidate,omitempty"`
	Release       string `json:"release,omitempty"`
	Authorization string `json:"authorization"`
	Decision      string `json:"decision,omitempty"`
}

func (s *Service) Status() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusAt(time.Now().UTC())
}

func (s *Service) statusAt(at time.Time) (Status, error) {
	candidate, err := release.LoadCandidate(s.setupPath)
	if errors.Is(err, os.ErrNotExist) {
		return Status{Authorization: "none"}, nil
	}
	if err != nil {
		return Status{}, err
	}
	id, err := candidate.ID()
	if err != nil {
		return Status{}, err
	}
	setup, err := config.LoadSetupConfig(s.setupPath)
	if err != nil {
		return Status{}, err
	}
	action := "none"
	if authorization, authErr := release.LoadCandidateAuthorization(s.setupPath); authErr == nil && authorization.Candidate == id {
		action = authorization.Action
	} else if authErr != nil && !errors.Is(authErr, os.ErrNotExist) {
		return Status{}, authErr
	}
	decision := string(setup.Update.InstallationDecision(at, action == "approve"))
	if action == "reject" {
		decision = "rejected"
	}
	return Status{Candidate: id, Release: candidate.Release, Authorization: action, Decision: decision}, nil
}

func (s *Service) Authorize(action string) (release.CandidateAuthorization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	authorization, err := release.SetCandidateAuthorization(s.setupPath, action)
	if err != nil {
		return release.CandidateAuthorization{}, err
	}
	if err := lifecycle.RecordAdministrative(context.Background(), s.setupPath, "release_candidate_"+action, authorization.Candidate, "success"); err != nil {
		return authorization, err
	}
	return authorization, nil
}

func (s *Service) EnvList() (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setupstore.EnvList(s.setupPath)
}
func (s *Service) SecretList() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setupstore.SecretList(s.setupPath)
}
func (s *Service) EnvSet(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate("environment_set", name, func() error { return setupstore.EnvSet(s.setupPath, name, value) })
}
func (s *Service) EnvUnset(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate("environment_unset", name, func() error { return setupstore.EnvUnset(s.setupPath, name) })
}
func (s *Service) SecretSet(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate("secret_set", name, func() error { return setupstore.SecretSet(s.setupPath, name, value) })
}
func (s *Service) SecretUnset(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate("secret_unset", name, func() error { return setupstore.SecretUnset(s.setupPath, name) })
}

func (s *Service) mutate(kind, revision string, operation func() error) error {
	err := operation()
	outcome := "success"
	if err != nil {
		outcome = "failure"
	}
	eventErr := lifecycle.RecordAdministrative(context.Background(), s.setupPath, kind, revision, outcome)
	if err != nil {
		return err
	}
	return eventErr
}

// Handler exposes the authenticated local administration API.
func (s *Service) Handler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/status" {
			value, err := s.Status()
			writeJSON(w, value, err)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/secrets" {
			value, err := s.SecretList()
			writeJSON(w, value, err)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/env" {
			value, err := s.EnvList()
			writeJSON(w, value, err)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/env/") {
			name := path.Base(r.URL.Path)
			switch r.Method {
			case http.MethodPut:
				var request struct {
					Value string `json:"value"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				writeError(w, s.EnvSet(name, request.Value))
				return
			case http.MethodDelete:
				writeError(w, s.EnvUnset(name))
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/v1/secrets/") {
			name := path.Base(r.URL.Path)
			switch r.Method {
			case http.MethodPut:
				var request struct {
					Value string `json:"value"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				writeError(w, s.SecretSet(name, request.Value))
				return
			case http.MethodDelete:
				writeError(w, s.SecretUnset(name))
				return
			}
		}
		if r.Method == http.MethodPost && (r.URL.Path == "/v1/candidate/approve" || r.URL.Path == "/v1/candidate/reject") {
			action := strings.TrimPrefix(r.URL.Path, "/v1/candidate/")
			value, err := s.Authorize(action)
			writeJSON(w, value, err)
			return
		}
		http.NotFound(w, r)
	})
}

func writeJSON(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, fmt.Sprint(err), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, fmt.Sprint(err), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
