// Copyright 2026 Tamás Gulácsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package bufpool_test

import (
	"sync"
	"testing"

	"github.com/tgulacsi/go/bufpool"
)

func TestGetResetsBuffer(t *testing.T) {
	p := bufpool.New(16)

	b := p.Get()
	b.WriteString("dirty")
	p.Put(b)

	// Put no longer resets, but Get must hand out an empty buffer.
	b2 := p.Get()
	if b2.Len() != 0 {
		t.Fatalf("Get returned non-empty buffer: %q", b2.String())
	}
	p.Put(b2)
}

func TestPutDoesNotModifyBuffer(t *testing.T) {
	p := bufpool.New(16)

	b := p.Get()
	const want = "dirty"
	b.WriteString(want)
	p.Put(b)

	// Intentionally inspect the buffer after Put: Put must not touch it.
	// (Using it after Put is still a contract violation, but Put itself
	// must not clear it.)
	if b.Len() != len(want) || b.String() != want {
		t.Fatalf("Put modified the buffer: len=%d, value=%q", b.Len(), b.String())
	}
}

func TestPutNil(t *testing.T) {
	p := bufpool.New(16)
	p.Put(nil) // must not panic

	bufpool.Put(nil)
	bufpool.PutBuilder(nil)
}

func TestNewNegativePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New(-1) did not panic")
		}
	}()
	bufpool.New(-1)
}

func TestGetBuilderResets(t *testing.T) {
	p := bufpool.NewStrings()

	b := p.Get()
	b.WriteString("dirty")
	p.Put(b)

	// Put must not reset the builder...
	if b.Len() != len("dirty") || b.String() != "dirty" {
		t.Fatalf("Put modified the builder: len=%d, value=%q", b.Len(), b.String())
	}
	// ...but Get must hand out an empty one.
	b2 := p.Get()
	if b2.Len() != 0 {
		t.Fatalf("Get returned non-empty builder: %q", b2.String())
	}
	p.Put(b2)
}

func TestDefaultPoolReuse(t *testing.T) {
	b := bufpool.Get()
	if b == nil {
		t.Fatal("Get returned nil")
	}
	b.WriteString("x")
	bufpool.Put(b)

	b2 := bufpool.Get()
	if b2.Len() != 0 {
		t.Fatalf("Get returned non-empty buffer: %q", b2.String())
	}
	bufpool.Put(b2)
}

// TestPoolConcurrent exercises Get/Put from several goroutines; run with -race.
func TestPoolConcurrent(t *testing.T) {
	p := bufpool.New(64)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				b := p.Get()
				if b.Len() != 0 {
					t.Errorf("Get returned non-empty buffer: %q", b.String())
					return
				}
				b.WriteString("hello")
				if b.Len() != 5 {
					t.Errorf("Len = %d, want 5", b.Len())
					return
				}
				p.Put(b)
			}
		}()
	}
	wg.Wait()
}
