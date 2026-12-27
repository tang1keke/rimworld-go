// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const gamePath = "rimworld-go/internal/application/game"

// packageRule says where an old package went.
type packageRule struct {
	To   string `json:"to"`
	Move bool   `json:"move"` // rewrite its files into To; otherwise To exists already
	// Files are patterns of the files that move; the rest of the package is the
	// core's and stays where it is. None means all of them.
	Files []string `json:"files"`
	files []*regexp.Regexp
}

// objectRule renames one old object. A rule with a Note is a difference in
// meaning: the call is rewritten and stays on the list.
type objectRule struct {
	To   string `json:"to"`
	Note string `json:"note"`
	// Call writes a call of a function or method another way: $r is the
	// receiver, $1, $2 the arguments and {path} an imported package.
	Call string `json:"call"`
}

// group is one slice: the old functions, types or files it starts from.
type group struct {
	Name  string   `json:"name"`
	Roots []string `json:"roots"` // "Game.foo", "foo", "foo@ConstName", "file:behavior_x.go", "package:<path>"
}

// table is the rename table and the plan. Object names are written
// "<package path>.<Type>.<member>"; a name without a slash is in package game.
type table struct {
	Target   string                 `json:"target"` // import path of the package the readers move to
	Host     []string               `json:"host"`   // patterns of old game files whose helpers may follow a root
	Hooks    []string               `json:"hooks"`  // patterns of old functions whose calls are dropped
	Packages map[string]packageRule `json:"packages"`
	Objects  map[string]objectRule  `json:"objects"`
	Leave    map[string]string      `json:"leave"` // old object -> why it never moves
	// Split names functions that are moved once per value of a parameter.
	Split       map[string]string `json:"split"`       // old function -> parameter
	SplitConsts string            `json:"splitConsts"` // "<package path>.<Prefix>" of the parameter's constants
	Groups      []group           `json:"groups"`
	host, hks   []*regexp.Regexp
}

func readTable(path string) (*table, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseTable(b)
}

func parseTable(b []byte) (*table, error) {
	c := &table{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	compile := func(in []string) ([]*regexp.Regexp, error) {
		var out []*regexp.Regexp
		for _, s := range in {
			re, err := regexp.Compile(s)
			if err != nil {
				return nil, err
			}
			out = append(out, re)
		}
		return out, nil
	}
	var err error
	if c.host, err = compile(c.Host); err != nil {
		return nil, err
	}
	if c.hks, err = compile(c.Hooks); err != nil {
		return nil, err
	}
	for k, r := range c.Packages {
		if r.files, err = compile(r.Files); err != nil {
			return nil, err
		}
		c.Packages[k] = r
	}
	objects := map[string]objectRule{}
	for k, v := range c.Objects {
		if v.To != "" {
			v.To = fullKey(v.To)
		}
		objects[fullKey(k)] = v
	}
	c.Objects = objects
	leave := map[string]string{}
	for k, v := range c.Leave {
		leave[fullKey(k)] = v
	}
	c.Leave = leave
	split := map[string]string{}
	for k, v := range c.Split {
		split[fullKey(k)] = v
	}
	c.Split = split
	if !isOwn(c.Target) {
		return nil, fmt.Errorf("target %q is not a package of the game", c.Target)
	}
	return c, nil
}

func fullKey(k string) string {
	if strings.Contains(k, "/") {
		return k
	}
	return gamePath + "." + k
}

func shortKey(k string) string {
	return strings.TrimPrefix(strings.TrimPrefix(k, gamePath+"."), "rimworld-go/internal/")
}

func anyMatch(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
