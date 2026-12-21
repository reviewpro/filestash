package common

import (
	"sync"
	"testing"
	"time"
)

// setFormValue writes a value straight into the form tree, without Set, so the test does
// not persist anything to the config file on disk.
func setFormValue(t *testing.T, c *Configuration, title string, name string, value interface{}) {
	t.Helper()
	for i := range c.Form {
		if c.Form[i].Title != title {
			continue
		}
		for j := range c.Form[i].Elmnts {
			if c.Form[i].Elmnts[j].Name == name {
				c.Form[i].Elmnts[j].Value = value
				return
			}
		}
	}
	t.Fatalf("config key %s.%s not found", title, name)
}

// Regression test for the admin authentication bypass: Get stored the selected element in a
// field shared by every request, so a reader of "auth.admin" could get the value of another
// key read at the same time, see an empty admin password and skip the admin check.
func TestConfigGetReturnsTheRequestedKeyUnderConcurrency(t *testing.T) {
	c := NewConfiguration()
	setFormValue(t, &c, "auth", "admin", "$2a$10$adminhash")
	setFormValue(t, &c, "general", "host", "")

	const readers = 8
	const iterations = 20000
	var wrong int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for r := 0; r < readers; r++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				if c.Get("auth.admin").String() != "$2a$10$adminhash" {
					mu.Lock()
					wrong++
					mu.Unlock()
				}
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				_ = c.Get("general.host").String()
			}
		}()
	}
	wg.Wait()
	if wrong != 0 {
		t.Fatalf("auth.admin returned another key's value %d times out of %d", wrong, readers*iterations)
	}
}

// Regression test: Set on a key that resolves to no element returned while still holding the
// configuration mutex, so every later Get blocked forever.
func TestConfigSetOnMissingElementReleasesTheLock(t *testing.T) {
	c := NewConfiguration()
	c.Get("").Set("value")

	done := make(chan struct{})
	go func() {
		_ = c.Get("general.name").String()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Get blocked after Set on a missing element: the mutex was not released")
	}
}

func TestConfigGetFallsBackToDefaultWhenValueIsNil(t *testing.T) {
	c := NewConfiguration()
	if got := c.Get("general.port").Int(); got != 8334 {
		t.Fatalf("general.port = %d, want the default 8334", got)
	}
	setFormValue(t, &c, "general", "port", float64(9000))
	if got := c.Get("general.port").Int(); got != 9000 {
		t.Fatalf("general.port = %d, want the stored 9000", got)
	}
}

func TestConfigGetOnEmptyKeyReadsAsNil(t *testing.T) {
	c := NewConfiguration()
	if got := c.Get("").Interface(); got != nil {
		t.Fatalf("Get(\"\").Interface() = %v, want nil", got)
	}
	if got := c.Get("").String(); got != "" {
		t.Fatalf("Get(\"\").String() = %q, want empty", got)
	}
}

func TestConfigSchemaRunsCallbackThatReadsTheConfiguration(t *testing.T) {
	c := NewConfiguration()
	done := make(chan string)
	go func() {
		v := c.Get("features.test.flag").Schema(func(f *FormElement) *FormElement {
			f.Type = "boolean"
			f.Default = c.Get("general.name").String() != ""
			return f
		}).Bool()
		done <- map[bool]string{true: "true", false: "false"}[v]
	}()
	select {
	case got := <-done:
		if got != "true" {
			t.Fatalf("features.test.flag = %s, want the default true set by Schema", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Schema deadlocked when its callback read another key")
	}
}
