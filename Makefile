export CGO_ENABLED = 0

# TAGS=gogpui_devshaders compiles the shaders at run time, without Xcode.
TAGS    ?=
CORE    := ./pkg/scene/... ./pkg/text/... ./pkg/layout/... ./pkg/gpui/... ./pkg/ui/... ./pkg/markdown ./pkg/platform
NATIVE  := ./pkg/internal/objcrt/... ./pkg/platform/darwin/... ./pkg/renderer/metal/...
SHADERS := pkg/renderer/metal/shaders
DEMO    ?= bin/cards
LIMIT   := 15000000

.PHONY: test cross size cover soak shaders bench agent-demo

test:
	go vet -tags "$(TAGS)" ./...
	go test -race -short -tags gogpui_debug $(CORE)
	go test -tags gogpui_debug ./pkg/text ./pkg/ui
	go test -run 'Costs?Little' ./pkg/ui ./pkg/markdown
	go test -tags "$(TAGS)" $(NATIVE)
	go test -tags gogpui_devshaders ./pkg/renderer/metal
	go test -tags "$(TAGS)" ./cmd/...

cross:
	GOOS=windows GOARCH=amd64 go build $(CORE)
	GOOS=linux GOARCH=amd64 go build $(CORE)
	GOOS=darwin GOARCH=amd64 go build -tags "$(TAGS)" ./...
	go build -tags "$(TAGS)" ./...

# Fails when the stripped cards demo is larger than 15 MB.
size:
	go build -tags "$(TAGS)" -ldflags="-s -w" -o $(DEMO) ./cmd/demo/cards
	@bytes=$$(wc -c < $(DEMO)); echo "$(DEMO): $$bytes bytes"; test $$bytes -le $(LIMIT)

# Fails when the tests reach less than 80% of the layout, scene, or hitbox code.
cover:
	@mkdir -p bin
	@go test -coverprofile=bin/cover.out ./pkg/layout ./pkg/scene ./pkg/gpui
	@awk -F'[: ]' ' \
		{ part = "" } \
		/\/pkg\/layout\// { part = "layout" } \
		/\/pkg\/scene\// { part = "scene" } \
		/\/pkg\/gpui\/hitbox\.go/ { part = "hitbox" } \
		part { all[part] += $$3; if ($$4 > 0) run[part] += $$3 } \
		END { \
			split("layout scene hitbox", parts, " "); \
			for (i = 1; i <= 3; i++) { \
				p = parts[i]; share = all[p] ? 100 * run[p] / all[p] : 0; \
				printf "%s: %.1f%%\n", p, share; \
				if (share < 80) low = 1 \
			} \
			exit low \
		}' bin/cover.out

# Fails when memory grows by more than 8 MB while long lists scroll for 20,000 frames.
soak:
	@mkdir -p bin
	GOGPUI_SOAK=1 go test -count=1 -v -run TestSoak -memprofile bin/soak.mem -o bin/soak.test -tags "$(TAGS)" ./pkg/platform/darwin

# Compiles the shaders. Needs Xcode with its Metal toolchain, which
# "xcodebuild -downloadComponent MetalToolchain" installs.
shaders:
	@mkdir -p bin
	xcrun -sdk macosx metal -std=metal3.1 -mmacosx-version-min=14.0 -c $(SHADERS)/shaders.metal -o bin/shaders.air
	xcrun -sdk macosx metallib bin/shaders.air -o $(SHADERS)/shaders.metallib
	shasum -a 256 < $(SHADERS)/shaders.metal | cut -c1-64 > $(SHADERS)/shaders.sha256

# Leave the computer unlocked and idle while this runs.
bench:
	python3 bench/measure.py --tags "$(TAGS)"

# make demo-shell, demo-cards, demo-quads, demo-text, demo-languages, demo-list, demo-clock, demo-native, demo-mac, demo-components; ARGS="-seconds 10 -inactive"
demo-%:
	go run -tags "$(TAGS)" ./cmd/demo/$* $(ARGS)

# The screens of an app for AI agents. The agent is simulated.
agent-demo:
	go run -tags "$(TAGS)" ./cmd/agent-demo $(ARGS)

# make example-popover, or another folder in cmd/examples
example-%:
	go run -tags "$(TAGS)" ./cmd/examples/$* $(ARGS)
