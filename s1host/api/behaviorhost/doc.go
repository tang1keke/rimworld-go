// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package behaviorhost runs the providers of the selected modules beside a
// game: it hands them events and tick-scoped reads, checks what they propose
// and queues their commands like a player's.
package behaviorhost
