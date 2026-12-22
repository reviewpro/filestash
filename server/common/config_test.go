package common

import (
	"encoding/json"
	"strings"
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

// formValue reads a value straight from the form tree, the copy Save writes to disk.
func formValue(t *testing.T, c *Configuration, title string, name string) interface{} {
	t.Helper()
	for i := range c.Form {
		if c.Form[i].Title != title {
			continue
		}
		for j := range c.Form[i].Elmnts {
			if c.Form[i].Elmnts[j].Name == name {
				return c.Form[i].Elmnts[j].Value
			}
		}
	}
	t.Fatalf("config key %s.%s not found", title, name)
	return nil
}

// Regression test: declaring a new key appends to the form's element slice, which can move
// it to a new array. The cache still pointed at the old array, so a later write of a sibling
// key went to a copy that Save never writes, and was lost.
func TestConfigWriteAfterNewKeyInSameFormReachesTheTree(t *testing.T) {
	c := NewConfiguration()
	_ = c.Get("general.name").String() // cache a pointer into general's elements
	_ = c.Get("general.brand_new_key").String()
	c.Get("general.name").setValue("renamed")

	if got := formValue(t, &c, "general", "name"); got != "renamed" {
		t.Fatalf("general.name in the tree = %v, want renamed: the write went to a stale copy", got)
	}
}

// Regression test: a handle kept a pointer into its form's elements, so after another Get
// appended a key to the same form, a write through the handle went to a stale copy.
func TestConfigHandleHeldAcrossNewKeyInSameForm(t *testing.T) {
	c := NewConfiguration()
	h := c.Get("general.name")
	_ = c.Get("general.another_new_key").String()
	h.setValue("renamed")

	if got := formValue(t, &c, "general", "name"); got != "renamed" {
		t.Fatalf("general.name in the tree = %v, want renamed: the write went to a stale copy", got)
	}
}

// Regression test: a Schema callback that declares a new key in the same form moved the
// elements while the callback ran, and the element written back was the stale copy.
func TestConfigSchemaCallbackAddingKeyInSameForm(t *testing.T) {
	c := NewConfiguration()
	c.Get("general.declared_key").Schema(func(f *FormElement) *FormElement {
		for i := 0; i < 64; i++ { // enough new keys to outgrow the form's spare capacity
			_ = c.Get("general.other_new_key_" + string(rune('a'+i%26)) + string(rune('a'+i/26))).String()
		}
		f.Type = "text"
		f.Default = "declared"
		return f
	})
	if got := c.Get("general.declared_key").String(); got != "declared" {
		t.Fatalf("general.declared_key = %q, want the default declared by Schema", got)
	}
}

// Regression test: MarshalJSON (the private config sent to the admin) walked the form tree
// without the lock while Get could append a new key to it.
func TestConfigMarshalJSONWhileKeysAreAdded(t *testing.T) {
	c := NewConfiguration()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			_ = c.Get("features.dynamic.key_" + string(rune('a'+i%26)) + string(rune('a'+i/26%26))).String()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			if _, err := c.MarshalJSON(); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	wg.Wait()
}

// Casting passed the session token in the URL, which the server no longer reads, so the
// feature is off by default.
func TestConfigChromecastIsOffByDefault(t *testing.T) {
	c := NewConfiguration()
	if c.Get("features.protection.enable_chromecast").Bool() {
		t.Fatal("enable_chromecast defaults to true")
	}
}

// Regression test: an installation that saved enable_chromecast=true before the default
// changed still showed casting in the public configuration.
func TestConfigExportHidesChromecastEvenWhenSavedOn(t *testing.T) {
	c := NewConfiguration()
	c.Get("features.protection.enable_chromecast").setValue(true)
	b, err := json.Marshal(c.Export())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"enable_chromecast":false`) {
		t.Fatalf("public config = %s, want enable_chromecast false", b)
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
