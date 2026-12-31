//===----------------------------------------------------------------------===//
// Copyright © 2024-2026 Apple Inc. and the Pkl project authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//===----------------------------------------------------------------------===//

package pkl

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/apple/pkl-go/pkl/internal"
	"github.com/apple/pkl-go/pkl/internal/msgapi"
	"github.com/stretchr/testify/assert"
)

type fakeEvaluatorImpl struct {
	in      chan msgapi.IncomingMessage
	out     chan msgapi.OutgoingMessage
	version string
	closed  chan error
}

func (f *fakeEvaluatorImpl) getVersion() (*internal.Semver, error) {
	if f.version == "" {
		return internal.PklVersion0_25, nil
	}
	return internal.ParseSemver(f.version)
}

func (f *fakeEvaluatorImpl) init() error {
	return nil
}

func (f *fakeEvaluatorImpl) deinit() error {
	return nil
}

func (f *fakeEvaluatorImpl) inChan() chan msgapi.IncomingMessage {
	return f.in
}

func (f *fakeEvaluatorImpl) outChan() chan msgapi.OutgoingMessage {
	return f.out
}

func (f *fakeEvaluatorImpl) closedChan() chan error {
	return f.closed
}

var _ evaluatorManagerImpl = (*fakeEvaluatorImpl)(nil)

func newFakeEvaluatorManager() *evaluatorManager {
	impl := &fakeEvaluatorImpl{
		in:     make(chan msgapi.IncomingMessage),
		out:    make(chan msgapi.OutgoingMessage),
		closed: make(chan error),
	}
	return &evaluatorManager{
		impl:              impl,
		interrupts:        &sync.Map{},
		evaluators:        &sync.Map{},
		pendingEvaluators: &sync.Map{},
		getVersion:        sync.OnceValues(impl.getVersion),
	}
}

func syncMapLen(m *sync.Map) int {
	length := 0
	m.Range(func(_, _ any) bool {
		length++
		return true
	})
	return length
}

func TestEvaluatorManager_listenContinuesAfterUnknownCreateEvaluatorResponse(t *testing.T) {
	m := newFakeEvaluatorManager()
	impl := m.impl.(*fakeEvaluatorImpl)
	impl.in = make(chan msgapi.IncomingMessage, 2)

	const knownRequestID int64 = 1
	response := make(chan *msgapi.CreateEvaluatorResponse, 1)
	m.pendingEvaluators.Store(knownRequestID, response)
	impl.in <- &msgapi.CreateEvaluatorResponse{RequestId: 2}
	impl.in <- &msgapi.CreateEvaluatorResponse{RequestId: knownRequestID}
	close(impl.in)

	go m.listen()
	select {
	case <-response:
	case <-time.After(time.Second):
		t.Fatal("dispatcher stopped after an unknown create evaluator response")
	}
}

func TestEvaluatorManager_lateCreateEvaluatorResponseDoesNotBlockDispatcher(t *testing.T) {
	m := newFakeEvaluatorManager()
	impl := m.impl.(*fakeEvaluatorImpl)
	impl.in = make(chan msgapi.IncomingMessage, 2)
	impl.out = make(chan msgapi.OutgoingMessage, 1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	evaluator, err := m.NewEvaluator(ctx)
	assert.Nil(t, evaluator)
	assert.ErrorIs(t, err, context.Canceled)

	request := (<-impl.out).(*msgapi.CreateEvaluator)
	subsequentRequestID := request.RequestId + 1
	subsequentResponse := make(chan *msgapi.CreateEvaluatorResponse, 1)
	m.pendingEvaluators.Store(subsequentRequestID, subsequentResponse)
	impl.in <- &msgapi.CreateEvaluatorResponse{RequestId: request.RequestId}
	impl.in <- &msgapi.CreateEvaluatorResponse{RequestId: subsequentRequestID}
	close(impl.in)

	go m.listen()
	select {
	case <-subsequentResponse:
	case <-time.After(time.Second):
		t.Fatal("late create evaluator response blocked the dispatcher")
	}
}

func TestEvaluatorManager_NewEvaluatorWithCanceledContext(t *testing.T) {
	m := newFakeEvaluatorManager()
	impl := m.impl.(*fakeEvaluatorImpl)
	impl.out = make(chan msgapi.OutgoingMessage, 1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	evaluator, err := m.NewEvaluator(ctx)

	assert.Nil(t, evaluator)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, syncMapLen(m.pendingEvaluators))
}

func TestEvaluator_EvaluateExpressionRawWithCanceledContext(t *testing.T) {
	m := newFakeEvaluatorManager()
	impl := m.impl.(*fakeEvaluatorImpl)
	impl.in = make(chan msgapi.IncomingMessage, 2)
	impl.out = make(chan msgapi.OutgoingMessage, 1)
	e := &evaluator{
		evaluatorId:     1,
		manager:         m,
		pendingRequests: &sync.Map{},
		logger:          NoopLogger,
	}
	m.evaluators.Store(e.evaluatorId, e)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := e.EvaluateExpressionRaw(ctx, TextSource("42"), "")

	assert.Nil(t, result)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, syncMapLen(e.pendingRequests))

	request := (<-impl.out).(*msgapi.Evaluate)
	subsequentRequestID := request.RequestId + 1
	subsequentResponse := make(chan *msgapi.CreateEvaluatorResponse, 1)
	m.pendingEvaluators.Store(subsequentRequestID, subsequentResponse)
	impl.in <- &msgapi.EvaluateResponse{RequestId: request.RequestId, EvaluatorId: e.evaluatorId}
	impl.in <- &msgapi.CreateEvaluatorResponse{RequestId: subsequentRequestID}
	close(impl.in)

	go m.listen()
	select {
	case <-subsequentResponse:
	case <-time.After(time.Second):
		t.Fatal("late evaluate response blocked the dispatcher")
	}
}

func TestEvaluatorManager_interrupt_NewEvaluator(t *testing.T) {
	m := newFakeEvaluatorManager()
	defer assert.NoError(t, m.Close())
	go m.listen()
	go func() {
		m.interrupt(errors.New("test interruption"))
	}()
	evaluator, err := m.NewEvaluator(context.Background())
	assert.Nil(t, evaluator)
	assert.Error(t, err, "test interruption")
}

func TestEvaluatorManager_interrupt_Close(t *testing.T) {
	m := newFakeEvaluatorManager()
	go m.listen()
	go func() {
		_ = m.Close()
	}()
	evaluator, err := m.NewEvaluator(context.Background())
	assert.Nil(t, evaluator)
	assert.EqualError(t, err, "EvaluatorManager has been closed")
}

func TestNextRequestIdIsUniqueAcrossGoroutines(t *testing.T) {
	const goroutines = 64
	const idsPerGoroutine = 1000
	manager := &evaluatorManager{}
	ids := make(chan int64, goroutines*idsPerGoroutine)
	var start, done sync.WaitGroup
	start.Add(1)
	for range goroutines {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			for range idsPerGoroutine {
				ids <- manager.nextRequestId()
			}
		}()
	}
	start.Done()
	done.Wait()
	close(ids)

	seen := make(map[int64]bool, goroutines*idsPerGoroutine)
	for id := range ids {
		assert.False(t, seen[id], "duplicate request id %d", id)
		seen[id] = true
	}
}

// interrupt() and closeEvaluator() range over the interrupt channels while a
// caller's deferred nevermind() may remove its channel and return, so a send can
// land on a channel nobody is reading anymore.
func TestEvaluatorManager_interruptWithoutReceiver(t *testing.T) {
	m := newFakeEvaluatorManager()
	ch, nevermind := m.interrupted(0)
	nevermind()
	m.interrupts.Store(ch, int64(0))
	m.interrupt(errors.New("first"))
	m.interrupt(errors.New("second"))
	assert.EqualError(t, <-ch, "first")
}

func TestEvaluatorManager_closeEvaluatorWithoutReceiver(t *testing.T) {
	m := newFakeEvaluatorManager()
	go func() {
		<-m.impl.outChan()
	}()
	ev := &evaluator{evaluatorId: 1, manager: m, pendingRequests: &sync.Map{}}
	ch, nevermind := m.interrupted(ev.evaluatorId)
	nevermind()
	m.interrupts.Store(ch, ev.evaluatorId)
	m.interrupt(errors.New("test interruption"))
	m.closeEvaluator(ev)
	assert.EqualError(t, <-ch, "test interruption")
}

func TestEvaluatorManager_interruptRacingNevermind(t *testing.T) {
	const goroutines = 64
	m := newFakeEvaluatorManager()
	var done sync.WaitGroup
	for range goroutines {
		done.Add(1)
		go func() {
			defer done.Done()
			_, nevermind := m.interrupted(0)
			nevermind()
		}()
	}
	finished := make(chan struct{})
	go func() {
		done.Wait()
		close(finished)
	}()
	for {
		select {
		case <-finished:
			assert.Equal(t, 0, syncMapLen(m.interrupts))
			return
		default:
			m.interrupt(errors.New("test interruption"))
		}
	}
}

func TestEvaluatorManager_closeErrReturnsWhileCallParked(t *testing.T) {
	m := newFakeEvaluatorManager()
	ch, nevermind := m.interrupted(0)
	defer nevermind()
	cause := errors.New("pkl process died")
	assert.NoError(t, m.closeErr(cause))
	// closeErr returned while the caller was still parked; the caller must
	// receive the same error value when it reaches its select.
	select {
	case err := <-ch:
		assert.True(t, errors.Is(err, cause))
	case <-time.After(time.Second):
		t.Fatal("parked caller never received the close error")
	}
}

func TestEvaluatorManager_interruptedAfterClose(t *testing.T) {
	m := newFakeEvaluatorManager()
	assert.NoError(t, m.Close())
	// A registration arriving after shutdown must be interrupted immediately,
	// not park: the broadcast in closeErr has already happened without it.
	ch, nevermind := m.interrupted(0)
	defer nevermind()
	select {
	case err := <-ch:
		assert.Nil(t, err)
	case <-time.After(time.Second):
		t.Fatal("late registration parked instead of being interrupted")
	}
}
