package release

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"time"
)

type checkpoint struct {
	Version int       `json:"version"`
	Digest  string    `json:"digest"`
	Attempt string    `json:"attempt"`
	Phase   string    `json:"phase"`
	Updated time.Time `json:"updated"`
}

var attemptID = regexp.MustCompile("^[A-Z2-7]{26,64}$")

func readCheckpoint(cache *os.Root, pin string) (checkpoint, error) {
	var c checkpoint
	name := pin + ".json"
	info, err := cache.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return c, errors.New("invalid checkpoint file")
	}
	data, err := cache.ReadFile(name)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(data, &c) != nil || c.Version != 1 || c.Digest != pin || !attemptID.MatchString(c.Attempt) || c.Updated.IsZero() {
		return c, errors.New("invalid or unsupported staging checkpoint")
	}
	switch c.Phase {
	case "copying", "ready", "staged", "failed":
		return c, nil
	default:
		return c, errors.New("unknown staging phase")
	}
}

func (c *checkpoint) record(cache *os.Root, phase string) error {
	previous := c.Phase
	c.Phase = phase
	c.Updated = time.Now().UTC()
	name := ".checkpoint-" + rand.Text()
	f, err := cache.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer cache.Remove(name)
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = cache.Rename(name, c.Digest+".json"); err != nil {
		return err
	}
	slog.Info("staging transition", "digest", c.Digest, "attempt", c.Attempt, "from", previous, "to", phase)
	return nil
}

func reconcile(cache *os.Root, source, pin string) error {
	guard, err := cache.OpenFile("staging.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err := lock(guard); err != nil {
		return fmt.Errorf("lock staging: %w", err)
	}

	c, err := readCheckpoint(cache, pin)
	if err != nil {
		return err
	}
	present, err := verified(cache, pin, pin)
	if err != nil {
		return err
	}
	if present && c.Phase == "staged" {
		return nil
	}
	if c.Phase == "ready" || c.Phase == "copying" {
		partial := c.partial()
		if !present && c.Phase == "ready" {
			ok, err := verified(cache, partial, pin)
			if err != nil {
				return err
			}
			if ok {
				if err := publish(cache, partial, pin); err != nil {
					return err
				}
				present = true
			}
		}
		if err := removePartial(cache, partial); err != nil {
			return err
		}
		if present {
			return c.record(cache, "staged")
		}
	}

	c = checkpoint{Version: 1, Digest: pin, Attempt: rand.Text(), Phase: c.Phase}
	if present {
		return c.record(cache, "staged")
	}
	if err := c.record(cache, "copying"); err != nil {
		return err
	}
	partial := c.partial()
	if err := stage(cache, source, pin, partial); err != nil {
		if cleanup := removePartial(cache, partial); cleanup != nil {
			return errors.Join(err, cleanup)
		}
		return errors.Join(err, c.record(cache, "failed"))
	}
	if err := c.record(cache, "ready"); err != nil {
		return err
	}
	if err := publish(cache, partial, pin); err != nil {
		return err
	}
	if err := removePartial(cache, partial); err != nil {
		return err
	}
	return c.record(cache, "staged")
}

func (c checkpoint) partial() string {
	return ".partial-" + c.Digest + "-" + c.Attempt
}

// Never sweep unrelated files or remove a directory in place of a partial.
func removePartial(cache *os.Root, name string) error {
	info, err := cache.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("invalid staging temporary file")
	}
	return cache.Remove(name)
}
