MODULE   := rimworld-go
BIN_DIR  := bin
CMDS     := game simulate benchmark replay contentlint

.PHONY: all
all: fmt vet lint arch test build

.PHONY: arch
arch:  ## the SOLID guard (.agents/specs/SOLID_GO.md §8) and the .agents layout guard (agents_test.go)
	go test -count=1 ./internal/arch/

.PHONY: build
build:
	@mkdir -p $(BIN_DIR)
	@for cmd in $(CMDS); do \
		echo "building $$cmd"; \
		go build -o $(BIN_DIR)/$$cmd ./cmd/$$cmd || exit 1; \
	done

.PHONY: fmt
fmt:
	gofmt -l .

.PHONY: fmt-fix
fmt-fix:
	gofmt -w .

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...

.PHONY: vuln
vuln:  ## known vulnerabilities in the code paths the game reaches
	go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

# gosec master 244f1f6 (PR #1803): v2.30.0 cannot load packages with long file lists (securego/gosec#1828); move to v2.30.1 once released.
GOSEC := github.com/securego/gosec/v2/cmd/gosec@v2.30.1-0.20261113154300-244f1f6f4d1d
GOSEC_FLAGS := -quiet -exclude-generated -nosec-require-rules -nosec-require-justification

.PHONY: gosec
gosec:  ## static security scan; G115 excluded except on untrusted-input packages (.agents/specs/GO_BEST_PRACTICES.md §66a)
	go run $(GOSEC) $(GOSEC_FLAGS) -exclude-dir=.loops -exclude=G115 ./...
	go run $(GOSEC) $(GOSEC_FLAGS) ./internal/adapters/outbound/wasmhost/... ./internal/application/modding/... ./internal/application/game/savefmt/...

.PHONY: licenses
licenses:  ## copy license files to third_party/go-modules for every release platform; list new modules in THIRD_PARTY_NOTICES.md, delete a dropped module's folder by hand
	GOBIN=$(CURDIR)/bin go install github.com/google/go-licenses/v2@v2.0.1
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 bin/go-licenses save ./cmd/game --ignore rimworld-go --force --save_path=bin/licenses/linux
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 bin/go-licenses save ./cmd/game --ignore rimworld-go --force --save_path=bin/licenses/windows
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 bin/go-licenses save ./cmd/game --ignore rimworld-go --force --save_path=bin/licenses/darwin
	mkdir -p third_party/go-modules/go
	cp -Rf bin/licenses/linux/. bin/licenses/windows/. bin/licenses/darwin/. third_party/go-modules/
	cp -f "$$(go env GOROOT)/LICENSE" third_party/go-modules/go/LICENSE
	chmod -R u+w bin/licenses third_party/go-modules

.PHONY: agent-budget
agent-budget:  ## how many parallel agents this machine's free RAM holds (PARALLEL_WORK §1)
	@go run ./cmd/rambudget

# $(TAG) names the log (bin/fps-$(TAG).log); RENDER_SCALE=0.75 overrides the map's render scale.
.PHONY: fps
fps:  ## uncapped frame-rate probe of the grown 500x500 colony at 3x, zoom 0.1 and 0.8 (PERF-002); run it alone
	@scripts/fpsprobe.sh $(or $(TAG),$(shell git rev-parse --short HEAD)) $(or $(SECONDS),60)

# GAR "always 60" matrix: every zoom and speed plus the midnight cells, VSync on (PERF-004); run it alone, window focused.
.PHONY: fps-matrix
fps-matrix:  ## VSync-on probe matrix of the grown 500x500 colony (bin/fpsmatrix-$(TAG).csv); run it alone
	@scripts/fpsmatrix.sh $(or $(TAG),$(shell git rev-parse --short HEAD)) $(or $(SECONDS),45)

# Archify (tt-a1i/archify, Apache-2.0) is a global skill, not a module: docs only, never CI (THIRD_PARTY_NOTICES "Docs tooling").
ARCHIFY ?= $(HOME)/.claude/skills/archify/bin/archify.mjs
DIAGRAMS := $(basename $(filter-out %.delivery.json %.receipt.json %.finalize-summary.json,$(wildcard docs/architecture/*.json)))

.PHONY: diagrams
diagrams:  ## re-render docs/architecture/*.html from their JSON specs with Archify (needs node and the archify skill)
	@command -v node >/dev/null || { echo "diagrams: install Node.js"; exit 1; }
	@test -f "$(ARCHIFY)" || { echo "diagrams: install Archify: npx -y skills@latest add https://archify.si --skill archify --agent claude-code --global --copy --yes"; exit 1; }
	@set -e; for f in $(DIAGRAMS); do \
		n=$$(basename $$f); t=$$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['diagram_type'])" $$f.json); \
		echo "diagram $$n ($$t)"; \
		ARCHIFY_UPDATE_CHECK_DISABLED=1 node "$(ARCHIFY)" finalize $$t $$f.json $$f.html --quality showcase --repo-root $(CURDIR) --out-dir bin/archify/$$n --json >/dev/null; \
	done
	@ARCHIFY_UPDATE_CHECK_DISABLED=1 node "$(ARCHIFY)" compare architecture docs/architecture/system-architecture.json docs/architecture/target-architecture.json docs/architecture/architecture-delta.html --repo-root $(CURDIR) >/dev/null

.PHONY: test
test: test-unit test-golden

.PHONY: test-journeys
test-journeys:  ## the player-journey suite (QA-001): fake input through the real Update/Draw loop
	go test -race -timeout 10m -run 'TestJourney' ./internal/adapters/inbound/ebiten/

.PHONY: test-unit
test-unit:
	go test -race -timeout 10m -cover $$(go list ./... | grep -vxF rimworld-go/internal/application/game/scalegolden)  # always -race, same budget as CI

.PHONY: test-golden
test-golden:  ## TestScaleGolden under -race at full ticks (its own CI job)
	go test -race -count=1 -v -timeout 15m ./internal/application/game/scalegolden/

# The headless benchmarks: everything but the Ebitengine renderer and the CLIs.
# .github/workflows/codspeed.yml runs the same packages under CodSpeed.
BENCH_PKGS := ./internal/application/... ./internal/domain/... ./internal/platform/... ./internal/adapters/outbound/... ./pkg/...

.PHONY: bench
bench:  ## the headless benchmarks CodSpeed runs on every pull request (BENCH=<regexp> to narrow)
	go test -run '^$$' -bench '$(or $(BENCH),.)' -timeout 30m $(BENCH_PKGS)

.PHONY: simulate
simulate:
	go run ./cmd/simulate --seed 1 --ticks 100 --width 20 --height 20

# ---- art (ART spec §25) -----------------------------------------------------
BLENDER ?= $(shell command -v blender 2>/dev/null || echo /Applications/Blender.app/Contents/MacOS/Blender)

.PHONY: art
art:  ## re-render every world sprite from assets/source/blender, then their normal maps
	"$(BLENDER)" -b --factory-startup -P assets/source/blender/build.py -- $(FAMILIES)
	$(MAKE) normals
	$(MAKE) atlas
	python3 assets/source/tools/validate_assets.py

.PHONY: art-menu
art-menu:  ## render the main-menu colony diorama (assets/source/blender/artlib/scenes/menu.py)
	"$(BLENDER)" -b --factory-startup -P assets/source/blender/build.py -- menu
	python3 assets/source/tools/validate_assets.py

.PHONY: portraits
portraits:  ## cut the storyteller busts from assets/source/raster/ui/portraits (needs python3 + Pillow + numpy)
	python3 assets/source/tools/portrait_cut.py

.PHONY: audio
audio:  ## render the procedural sound effects (cmd/audiogen) and update the sound list
	go run ./cmd/audiogen

.PHONY: music
music:  ## compose the music (cmd/audiogen/music.go) to Ogg Vorbis; needs ffmpeg with libvorbis
	go run ./cmd/audiogen -music

.PHONY: audio-check
audio-check:  ## validate the sound list against the files and the size budget
	go run ./cmd/audiogen -check

.PHONY: animal-audio
animal-audio:  ## process approved ElevenLabs animal takes to OGG (cmd/sfxgen; needs ffmpeg and oggenc)
	go run ./cmd/sfxgen -process

.PHONY: normals
normals:  ## write <sprite>_n.png normal maps (pkg/spritenormals, a port of spritefusion-sprite-normals)
	go run ./cmd/normalgen -dirs assets/generated/world $(NORMALS_ARGS)

.PHONY: wasm-fixtures
wasm-fixtures:  ## rebuild the Rust Wasm test fixtures (needs the pinned rustc and wasm32-unknown-unknown)
	scripts/wasm_fixtures.sh

.PHONY: art-check
art-check:  ## validate generated sprites against metadata, orphans and plant outlines
	python3 assets/source/tools/validate_assets.py
	go run ./cmd/atlasgen -family pawn -check
	go test -race -count=1 -run 'TestNoOrphanSprites|TestPlantRecipesHaveNoOutline' ./internal/adapters/inbound/ebiten/
	go test -race -count=1 -run 'TestAudioFilesMatchManifest' ./pkg/audiomanifest/

.PHONY: atlas
atlas:  ## pack atlas families into texture pages (cmd/atlasgen, NG-1)
	go run ./cmd/atlasgen -family pawn

.PHONY: art-prune
art-prune:  ## delete the git-ignored per-sprite pawn renders (NG-1 intermediates)
	git clean -fX -- assets/generated/world/pawn assets/metadata/pawn

.PHONY: art-capture
art-capture:  ## in-game screenshot of a scripted colony (real renderer)
	go build -o $(BIN_DIR)/game ./cmd/game
	$(BIN_DIR)/game -capture assets/generated/ingame_capture.png
	$(BIN_DIR)/game -capture assets/generated/ingame_architect.png -capture-ui architect
	$(BIN_DIR)/game -capture assets/generated/ingame_orders.png -capture-ui orders
	$(BIN_DIR)/game -capture assets/generated/ingame_menu.png -capture-ui menu
	$(BIN_DIR)/game -capture assets/generated/ingame_walls.png -scenario walls -capture-ticks 2 -capture-zoom 0.5

.PHONY: art-preview
art-preview:  ## contact sheet + ART §34 prototype scene
	python3 assets/source/tools/contact_sheet.py
	python3 assets/source/tools/compose_scene.py

# ---- gallery media (docs/media, docs/clips): animated WebP only -------------
SHOT := $(BIN_DIR)/game -capture

# $(call webp,DIR,NAME,FLAGS[,ENCODER ARGS]): record frames to bin/clips/NAME,
# encode DIR/NAME.webp (default quality 60, budget 1.4 MB; ENCODER ARGS may override)
define webp
	rm -rf $(BIN_DIR)/clips/$(2)
	$(SHOT) $(BIN_DIR)/clips/$(2)/f.png $(3)
	python3 scripts/frames_to_webp.py --frames '$(BIN_DIR)/clips/$(2)/f_*.png' --out $(1)/$(2).webp --quality 60 --max-bytes 1400000 $(4)
endef
clip = $(call webp,docs/clips,$(1),$(2),$(3))
still = $(call webp,docs/media,$(1),$(2))

.PHONY: media
media:  ## gallery stills as short animated WebPs in docs/media (needs python3 + Pillow)
	go build -o $(BIN_DIR)/game ./cmd/game
	$(call still,colony,-capture-ticks 12000 -capture-zoom 0.8 -capture-frames 180)
	$(call still,architect,-capture-ui architect -capture-frames 150)
	$(call still,farm,-capture-ui grow -capture-frames 150)
	$(call still,bills,-capture-ui bills -capture-frames 150)
	$(call still,siege,-scenario siege -capture-ui raid -capture-frames 180)
	$(call still,defense,-scenario defense -capture-ui defense -capture-ticks 60 -capture-zoom 0.8 -capture-frames 180)
	$(call still,combat,-scenario armory -capture-ui raid -capture-zoom 1.6 -capture-ticks 560 -capture-frames 180)
	$(call still,animals,-scenario animals -capture-ui pen -capture-frames 180)
	$(call still,research,-scenario research -capture-ui research -capture-frames 150)
	$(call still,medic,-scenario medic -capture-ui medic -capture-frames 150)
	$(call still,winter,-scenario winter -capture-ui winter -capture-frames 180)
	$(call still,rock,-scenario walls -capture-ticks 2 -capture-zoom 0.5 -capture-frames 150)
	$(call still,rock_close,-scenario walls -capture-ticks 2 -capture-zoom 1.2 -capture-frames 150)

.PHONY: clips
clips:  ## gallery animated WebP clips in docs/clips (needs python3 + Pillow)
	go build -o $(BIN_DIR)/game ./cmd/game
	$(call clip,lategame,-scenario lategame -capture-ui lategame -capture-ticks 1200 -capture-frames 360,--step 3 --fps 20 --quality 45 --max-bytes 2600000)
	$(call clip,colony_life,-capture-ui follow -capture-frames 240,--quality 45 --max-bytes 2000000)
	$(call clip,building,-capture-ticks 600 -capture-zoom 1.5 -capture-frames 240)
	$(call clip,combat,-capture-ui combat -capture-frames 180,--quality 50)
	$(call clip,raid,-scenario raid -capture-ui raid -capture-ticks 500 -capture-frames 300)
	$(call clip,animals,-scenario animals -capture-ui pen -capture-frames 240)
	$(call clip,melee,-scenario armory -capture-ui raid -capture-zoom 1.6 -capture-ticks 560 -capture-frames 240)
	$(call clip,chores,-scenario chores -capture-ui follow -capture-zoom 1.8 -capture-ticks 4000 -capture-frames 240,--quality 55)
	$(call clip,rain,-scenario rain -capture-ui weather -capture-zoom 1.4 -capture-frames 240,--quality 50)
	$(call clip,snow,-scenario snow -capture-ui weather -capture-zoom 1.4 -capture-ticks 12000 -capture-frames 240)
	$(call clip,grass,-capture-ui grass -capture-zoom 2 -capture-ticks 600 -capture-frames 240)
	$(call clip,burial,-scenario burial -capture-ui burial -capture-zoom 1.6 -capture-ticks 30 -capture-frames 300 -capture-speed 3)
	$(call clip,daycycle,-scenario sunny -capture-ui weather -capture-zoom 1.2 -capture-timelapse 250 -capture-frames 240,--fps 20 --quality 50 --max-bytes 2400000)
	$(call clip,roofs,-scenario roofs -hour 15 -capture-ui roofs -capture-ticks 7500 -capture-frames 240,--quality 50)
	$(call clip,zoo,-seed 2 -width 80 -height 60 -scenario zoo -hour 11 -capture-ui zoo -capture-zoom 0.85 -capture-frames 240,--quality 50 --max-bytes 2400000)
	$(call clip,bigmap,-seed 1 -width 500 -height 500 -scenario grown -capture-zoom 0.1 -capture-ticks 60 -capture-speed 3 -capture-frames 240,--quality 50 --max-bytes 2400000)
	$(call clip,bigmap_colony,-seed 1 -width 500 -height 500 -scenario grown -capture-zoom 0.35 -capture-ticks 60 -capture-speed 3 -capture-frames 240,--quality 50 --max-bytes 2400000)
	$(call clip,shadows,-scenario sunny -hour 6 -capture-ui follow -capture-zoom 2 -capture-timelapse 125 -capture-frames 240,--fps 20 --quality 50 --max-bytes 2400000)
	$(call clip,medical,-scenario bleeding -capture-ui follow -capture-zoom 1.6 -capture-ticks 60 -capture-frames 300 -capture-speed 2,--quality 50)
	$(call clip,surgery,-scenario surgery -capture-ui follow -capture-zoom 1.6 -capture-ticks 60 -capture-frames 240 -capture-speed 3,--quality 45)
	$(call clip,outbreak,-scenario outbreak -capture-zoom 1.1 -capture-ticks 120 -capture-frames 240 -capture-speed 2,--quality 50)
	$(call clip,turret,-scenario turret -capture-ui turret -capture-ticks 60 -capture-frames 240,--quality 50)
	$(call clip,trade,-scenario trade -capture-ui trade -capture-frames 130 -capture-speed 3,--quality 50)

.PHONY: clean
clean:
	rm -rf $(BIN_DIR)

.PHONY: run
run:  ## Run the game
	go run ./cmd/game

.PHONY: app-icon
app-icon:  ## regenerate the app icon (cmd/iconpack: packaging/icons + assets/generated/ui/app_icon; iconutil makes the .icns)
	go run ./cmd/iconpack
	iconutil -c icns packaging/icons/rimworld-go.iconset -o packaging/icons/rimworld-go.icns

# Next release tag from the highest vX.Y.Z tag (prereleases ignored). Tags HEAD
# locally only; pushing the tag runs the release workflow (.agents/specs/RELEASES.md).
LAST_TAG := $(shell git tag --list 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$$' | head -1)

define bump_tag
	@last="$(or $(LAST_TAG),v0.0.0)"; \
	if [ -n "$$(git status --porcelain)" ]; then echo "working tree not clean; commit first" >&2; exit 1; fi; \
	set -- $$(echo "$${last#v}" | tr . ' '); \
	case "$(1)" in \
		major) next="v$$(($$1 + 1)).0.0" ;; \
		minor) next="v$$1.$$(($$2 + 1)).0" ;; \
		fixup) next="v$$1.$$2.$$(($$3 + 1))" ;; \
	esac; \
	git tag "$$next" && echo "$$last -> $$next (local only; push with: git push origin $$next)"
endef

.PHONY: tag-major tag-minor tag-fixup
tag-major:  ## tag HEAD with the next major version (vX+1.0.0), locally
	$(call bump_tag,major)
tag-minor:  ## tag HEAD with the next minor version (vX.Y+1.0), locally
	$(call bump_tag,minor)
tag-fixup:  ## tag HEAD with the next patch version (vX.Y.Z+1), locally
	$(call bump_tag,fixup)

# Installers as the release workflow builds them (.agents/specs/RELEASES.md).
# DIST_TAG names and versions them; dist/ is gitignored.
DIST_TAG     ?= $(shell git describe --tags --match 'v*' --always 2>/dev/null || echo v0.0.0-dev)
DIST_LDFLAGS := -s -w -X $(MODULE)/internal/platform/buildinfo.Version=$(DIST_TAG)

.PHONY: dist-macos
dist-macos:  ## universal macOS binary, rimworld-go.app in dist/rimworld-go-$(DIST_TAG)-macos.dmg, then its smoke test (macOS only)
	@mkdir -p dist/macos-bin
	for arch in arm64 amd64; do \
		MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 GOOS=darwin GOARCH=$$arch \
			go build -trimpath -ldflags "$(DIST_LDFLAGS)" -o dist/macos-bin/rimworld-go-$$arch ./cmd/game || exit 1; \
	done
	lipo -create -output dist/macos-bin/rimworld-go dist/macos-bin/rimworld-go-arm64 dist/macos-bin/rimworld-go-amd64
	scripts/package_macos.sh dist/macos-bin/rimworld-go $(DIST_TAG)
	scripts/package_macos.sh smoke dist/rimworld-go-$(DIST_TAG)-macos.dmg $(DIST_TAG)

# A Linux binary needs cgo against X11, GL and ALSA, which a cross build
# from another OS lacks: the CGO_ENABLED=0 binary here does not run as the
# game. This target only checks the packaging layout (the .deb and .rpm
# file lists, the AppDir); the release workflow builds the real ones on
# Ubuntu 22.04 and smoke-tests them.
.PHONY: dist-linux-pkgs
dist-linux-pkgs:  ## .deb, .rpm and AppDir layout from a cross-built (non-runnable) linux binary; layout check only
	@mkdir -p dist/linux-bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(DIST_LDFLAGS)" -o dist/linux-bin/rimworld-go ./cmd/game
	scripts/package_linux.sh pkgs dist/linux-bin/rimworld-go $(DIST_TAG)
	scripts/package_linux.sh appimage dist/linux-bin/rimworld-go $(DIST_TAG)
