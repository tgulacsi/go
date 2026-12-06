/*
  Copyright 2018 Tamás Gulácsi

  Licensed under the Apache License, Version 2.0 (the "License");
  you may not use this file except in compliance with the License.
  You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

  Unless required by applicable law or agreed to in writing, software
  distributed under the License is distributed on an "AS IS" BASIS,
  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
  See the License for the specific language governing permissions and
  limitations under the License.
*/

// Package bufpool provides pools of reusable *bytes.Buffer and
// *strings.Builder values.
//
// Lifetime contract: a buffer returned by Get is owned by the caller until it
// is passed to Put. Put must be called exactly once, after the caller is done
// with the buffer. Once Put returns, neither the buffer nor any slice obtained
// from its Bytes method may be used anymore: the pool may hand the same buffer
// (and therefore the same backing array) to another goroutine. Get resets the
// buffer before returning it; Put deliberately does not modify the buffer, so
// a buffer that is wrongly retained keeps its contents until it is reused.
package bufpool

import (
	"bytes"
	"strings"
	"sync"
)

var Default = New(DefaultSize)

const DefaultSize = 8192

// New returns a pool of buffers with the given initial capacity.
// A zero size uses DefaultSize; New panics if size is negative.
func New(size int) *bufferPool {
	if size < 0 {
		panic("bufpool: negative size")
	}
	if size == 0 {
		size = DefaultSize
	}
	return &bufferPool{Pool: &sync.Pool{New: func() any { return bytes.NewBuffer(make([]byte, 0, size)) }}}
}

func Get() *bytes.Buffer    { return Default.Get() }
func Put(buf *bytes.Buffer) { Default.Put(buf) }

// Pool is a pool of reusable *bytes.Buffer values.
//
// See the package documentation for the lifetime contract.
type Pool interface {
	// Get returns an empty buffer owned by the caller.
	Get() *bytes.Buffer
	// Put returns buf to the pool. Put must be called exactly once per buffer
	// obtained from Get, and the caller must not use buf (or any slice
	// previously returned by buf.Bytes) after Put returns.
	Put(*bytes.Buffer)
}

type bufferPool struct {
	Pool *sync.Pool
}

func (p *bufferPool) Get() *bytes.Buffer {
	buf := p.Pool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}
func (p *bufferPool) Put(buf *bytes.Buffer) {
	if buf == nil {
		return
	}
	p.Pool.Put(buf)
}

func NewStrings() *stringsPool {
	return &stringsPool{Pool: &sync.Pool{New: func() any { return &strings.Builder{} }}}
}

var DefaultStrings = NewStrings()

// BuilderPool is a pool of reusable *strings.Builder values.
//
// See the package documentation for the lifetime contract.
type BuilderPool interface {
	// Get returns an empty builder owned by the caller.
	Get() *strings.Builder
	// Put returns buf to the pool. Put must be called exactly once per builder
	// obtained from Get, and the caller must not use buf after Put returns.
	Put(*strings.Builder)
}

func GetBuilder() *strings.Builder        { return DefaultStrings.Get() }
func PutBuilder(builder *strings.Builder) { DefaultStrings.Put(builder) }

type stringsPool struct {
	Pool *sync.Pool
}

func (p *stringsPool) Get() *strings.Builder {
	buf := p.Pool.Get().(*strings.Builder)
	buf.Reset()
	return buf
}
func (p *stringsPool) Put(buf *strings.Builder) {
	if buf == nil {
		return
	}
	p.Pool.Put(buf)
}
