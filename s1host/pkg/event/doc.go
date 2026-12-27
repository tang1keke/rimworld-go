// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package event is the one list of the simulation's event kinds, their
// payloads and the queue that carries them (ADR 0003). Owners emit past-tense
// facts at the write that made them true; the tick driver drains the queue
// once the tick's systems have run and delivers the batch, in emit order, to
// every executor (Starlark scripts and Go modules). The queue is empty at
// every tick's end, so it is in neither the state hash nor a save.
package event
