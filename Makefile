# Go, Node, golangci-lint, buf and the Go protobuf plugins are taken from PATH.
# `nix develop` puts the versions CI runs there (see flake.nix); `make tool_versions`
# prints the ones on PATH.

# ---------------------------------- Modules -----------------------------------
CORE     := libs/core/kernel
PLATFORM := libs/core/platform
ATOMICFILE := libs/shared/atomicfile
NOTE    := libs/shared/note
PLUGIN_CATALOG := libs/plugin/catalog
UI       := libs/ui/components
WORKBENCH := libs/ui/workbench
PHONE_UI := libs/ui/mobile
CORE_CLIENT := libs/core/client
PLUGIN_HOST := libs/plugin/host
PLUGIN_MANAGER := libs/plugin/manager
PROTOCOL := libs/shared/protocol
RERANK := libs/shared/rerank
SYNC_PROTOCOL := libs/shared/syncprotocol
ACCOUNT_PROTOCOL := libs/shared/accountprotocol
RESULT := libs/shared/result
PLUGIN_SDK := libs/plugin/sdk-ts
PLUGIN_SDK_GO := libs/plugin/sdk-go
# The base module of the Go plugin SDK and each feature module under it.
PLUGIN_SDK_GO_MODULES := $(patsubst %/go.mod,%,$(wildcard $(PLUGIN_SDK_GO)/go.mod $(PLUGIN_SDK_GO)/*/go.mod))
# Each module under libs/shared: the Go libraries that plugins import.
SHARED_GO_MODULES := $(patsubst %/go.mod,%,$(wildcard libs/shared/*/go.mod))

DESKTOP  := apps/desktop
MOBILE   := apps/mobile/notes
CLI      := apps/cli
DOCS     := apps/docs
LANDING  := apps/landing

ICON     := tools/build-icons
STORIES  := tools/ci-stories
PLUGIN_STORIES := tools/plugin-stories
COMMANDS := tools/ci-commands
PLUGIN_VERSIONS := tools/plugin-versions
PLUGIN_INDEX := tools/build-plugin-index
PLUGIN_BUNDLE := tools/bundle-plugins
CHECKS   := tools/checks
QUALITY  := tools/lint-quality
PLUGINS  := plugins
# Every directory under plugins/ holding a manifest.json is a plugin.
PLUGIN_DIRS := $(patsubst %/manifest.json,%,$(wildcard $(PLUGINS)/*/manifest.json))
TESTS    := tests

# Folder sharing of Numen Sync is in a plugin build only with NUMEN_SHARING=1: plugins_index writes the entries of
# plugins/numen-sync/sharing.json into its manifest, the frontend keeps the sharing code and the backend is built with
# the tag numen_sharing. The end-to-end and acceptance builds (plugins_build_debug) turn it on.
NUMEN_SHARING ?=
export NUMEN_SHARING
PLUGIN_GO_TAGS = $(if $(filter 1,$(NUMEN_SHARING)),numen_sharing)

INSTALL  ?= npm install

# The race detector runs in CI only: it makes the Go tests 3 to 4 times slower. CI passes GO_RACE=1.
GO_RACE  ?=
# Selection of `make checks`: TAGS=a,b (and), TAGS=a|b (or), EXCLUDE=tag, ONLY=names, CHANGED=1, LIST=1, SELFTEST=1.
TAGS     ?=
EXCLUDE  ?=
ONLY     ?=
CHANGED  ?=
LIST     ?=
SELFTEST ?=
CHECKS_ARGS = $(if $(TAGS),--tags '$(TAGS)') $(if $(EXCLUDE),--exclude '$(EXCLUDE)') $(if $(ONLY),--only '$(ONLY)') $(if $(CHANGED),--changed) $(if $(LIST),--list) $(if $(SELFTEST),--selftest)
GO_TEST_FLAGS := $(if $(GO_RACE),-race,)

# How many jobs the parallel targets (the gate, the plugin build and lint) run at once.
JOBS     ?= $(shell nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)
# Each golangci-lint and vue-tsc of a plugin uses every core, so the plugin lint runs half as many at once.
PLUGIN_LINT_JOBS ?= $(shell expr \( $(JOBS) + 1 \) / 2)
PLUGIN_BUILD_JOBS ?= $(JOBS)
# GNU make 4 keeps the output of a job together; make 3.81 on macOS has no such option.
OUTPUT_SYNC := $(if $(filter output-sync,$(.FEATURES)),--output-sync=target,)

EXE      ?=
ifeq ($(OS),Windows_NT)
EXE      := .exe
endif

# ------------------------------------ Help ------------------------------------
.PHONY: help
help: ## show available targets
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-28s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# ------------------------------- Workflow & CI --------------------------------
.PHONY: tool_versions
tool_versions: ## print the versions of the tools on PATH (nix develop provides the pinned ones)
	go version
	node --version
	golangci-lint --version
	buf --version
	protoc-gen-go --version
	protoc-gen-connect-go --version

.PHONY: install
install: ## fetch all workspace dependencies
	$(INSTALL)

.PHONY: compile
compile: lib_core_compile lib_platform_compile lib_atomicfile_compile lib_note_compile lib_plugin_catalog_compile lib_protocol_compile lib_result_compile lib_ui_components_compile lib_plugin_sdk_compile lib_core_client_compile lib_workbench_compile lib_mobile_ui_compile lib_plugin_host_compile lib_plugin_manager_compile lib_plugin_sdk_go_compile lib_shared_go_compile app_desktop_compile app_mobile_compile app_docs_compile app_landing_compile ## compile all modules and typecheck interfaces

.PHONY: build
build: interface lib_core_build app_desktop_build ## build all application artifacts

.PHONY: interface
interface: lib_workbench_build app_desktop_notes_build app_desktop_cards_build ## build UI pages into assets

.PHONY: generate
generate: lib_protocol_generate ## generate code from schema

.PHONY: generate-check
generate-check: lib_protocol_generate_check ## verify generated code matches schema

.PHONY: desktop
desktop: app_desktop_build ## build desktop application

.PHONY: desktop_modular
desktop_modular: interface plugins_build ## build desktop application in modular mode
	cd $(DESKTOP) && CGO_ENABLED=1 go build $(TAGS_FLAG) -o $(CURDIR)/numen-notes ./notes/cmd/numen-notes
	$(call bundle,Numen Notes,numen-notes,numen-notes-Info.plist,numen-notes.icns,desktop.notes)

# Each runs the target of that name in every plugin's own Makefile.
define run_in_plugins
	@set -e; for dir in $(PLUGIN_DIRS); do echo "$$dir"; $(MAKE) -C "$$dir" $(1); done
endef

.PHONY: plugins
plugins: plugins_build ## build every plugin

# The index of the plugins is written next to their folders before anything compiled or packaged
# from them reads it.
.PHONY: plugins_index
plugins_index: ## write plugins/plugins-index.json from the manifest of every plugin
	node $(PLUGIN_INDEX)/sharing.mjs
	node $(PLUGIN_INDEX)/build.mjs

.PHONY: plugins_index_test
plugins_index_test: ## test the plugin index build
	node --test $(PLUGIN_INDEX)/build.test.mjs $(PLUGIN_INDEX)/sharing.test.mjs $(PLUGIN_BUNDLE)/select.test.mjs

.PHONY: plugins_build
plugins_build: lib_ui_components_build plugins_index ## build every plugin, $(PLUGIN_BUILD_JOBS) at a time
	$(if $(PLUGIN_GO_TAGS),GOFLAGS=-tags=$(PLUGIN_GO_TAGS)) $(MAKE) -j $(PLUGIN_BUILD_JOBS) $(OUTPUT_SYNC) $(PLUGIN_BUILD_TARGETS)

# The plugins the end-to-end and acceptance runs start on mock engines: they hold the mock path of the numen_debug tag.
.PHONY: plugins_build_debug
plugins_build_debug: NUMEN_SHARING = 1
plugins_build_debug: lib_ui_components_build plugins_index ## build every plugin with the numen_debug tag and folder sharing
	GOFLAGS=-tags=numen_debug,$(PLUGIN_GO_TAGS) $(MAKE) -j $(PLUGIN_BUILD_JOBS) $(OUTPUT_SYNC) $(PLUGIN_BUILD_TARGETS)

PLUGIN_BUILD_TARGETS := $(addprefix plugins_build/,$(PLUGIN_DIRS))
.PHONY: $(PLUGIN_BUILD_TARGETS)
$(PLUGIN_BUILD_TARGETS): plugins_build/%:
	$(MAKE) -C $* build

.PHONY: plugins_lint
plugins_lint: lib_ui_components_build ## lint every plugin, $(PLUGIN_LINT_JOBS) at a time
	$(MAKE) -j $(PLUGIN_LINT_JOBS) $(OUTPUT_SYNC) $(PLUGIN_LINT_TARGETS)

PLUGIN_LINT_TARGETS := $(addprefix plugins_lint/,$(PLUGIN_DIRS))
.PHONY: $(PLUGIN_LINT_TARGETS)
$(PLUGIN_LINT_TARGETS): plugins_lint/%:
	$(MAKE) -C $* lint

.PHONY: plugins_test
plugins_test: lib_ui_components_build ## test every plugin
	$(call run_in_plugins,test)

# The plugins the tests of tests/plugins start in the real core.
CORE_TEST_PLUGINS := agents-mcp-server agents-tools-vault agents-tools-window connections-llm engines-embeddings engines-reranking numen-sync readers-epub todos tools-media-importer tools-saved-search tools-search-relevance tools-taxonomy tools-templates views-flashcards-studio views-media-viewer
# The plugins the tests with two synced computers start.
SYNC_TEST_PLUGINS := numen-account numen-sync agents-chat-history connections-llm engines-embeddings readers-epub tools-media-importer tools-search-relevance views-flashcards-studio
# Builds numen, the plugins named in $(1) and the tests of tests/plugins.
define build_plugin_tests
	cd $(CLI) && CGO_ENABLED=0 go build -o $(CURDIR)/$(TESTS)/plugins/bin/numen ./cmd/numen
	for plugin in $(1); do (cd $(PLUGINS)/$$plugin && go build -o bin/$$plugin ./backend) || exit 1; done
	cd $(TESTS)/plugins && go test -c -o bin/plugins.test .
endef
# On Linux the tests run in a network namespace that holds the loopback interface alone.
OFFLINE = $(if $(filter Linux,$(shell uname)),unshare -rn sh -c 'ip link set lo up && exec "$$@"' sh)
.PHONY: tests_plugins
tests_plugins: ## run plugins in the real core, without a window and without network
	$(call build_plugin_tests,$(CORE_TEST_PLUGINS))
	cd $(TESTS)/plugins && $(OFFLINE) bin/plugins.test -test.v -test.timeout=5m

.PHONY: tests_plugins_sync
tests_plugins_sync: ## sync two computers over the running stack, after eval "$$(make -s sync_stack_env)"
	$(call build_plugin_tests,$(SYNC_TEST_PLUGINS))
	cd $(TESTS)/plugins && NUMEN_SYNC_TEST_REQUIRED=1 bin/plugins.test -test.v -test.timeout=5m -test.run '^TestSync'

.PHONY: tests_plugins_lint
tests_plugins_lint: ## run linters for the tests of plugins in the real core
	cd $(TESTS)/plugins && go vet . && golangci-lint run .

.PHONY: plugins_clean
plugins_clean: ## remove what every plugin built
	$(call run_in_plugins,clean)

.PHONY: plugins_stories
plugins_stories: lib_ui_components_build ## draw the stories of every plugin, one engine at a time
	node $(STORIES)/run.mjs $(PLUGIN_STORIES) plugins $(PLUGIN_STORIES)/src

# Each plugin is packaged from a copy in a temporary folder whose manifest carries the version read from
# git, so the archive and its name carry that version and the plugin folder keeps 0.0.0.
.PHONY: plugins_package
plugins_package: plugins_build ## package every plugin into a zip archive under its dist, named with its stamped version
	@set -e; stage=$$(mktemp -d) && trap 'rm -rf "$$stage"' EXIT; \
	for dir in $(PLUGIN_DIRS); do \
		name=$$(basename "$$dir"); mkdir -p "$$stage/$$name"; \
		tar -C "$$dir" -cf - --exclude node_modules --exclude 'dist/*.zip' . | tar -C "$$stage/$$name" -xf -; \
	done; \
	node $(PLUGIN_VERSIONS)/stamp.mjs --plugins "$$stage"; \
	for dir in $(PLUGIN_DIRS); do \
		name=$$(basename "$$dir"); \
		(cd $(CLI) && go run ./cmd/numen plugin package "$$stage/$$name"); \
		mkdir -p "$$dir/dist"; mv "$$stage/$$name"/dist/*.zip "$$dir/dist/"; \
	done

.PHONY: cards
cards: app_desktop_cards_bin ## build the cards window

.PHONY: landing
landing: app_landing_build ## build landing site

.PHONY: shoot
shoot: app_landing_shoot ## take landing screenshots

.PHONY: icons
icons: tool_icon_build ## cut application icons

# --------------------------------- Lib: Core ----------------------------------
.PHONY: lib_core_build
lib_core_build: ## build core Go library
	cd $(CORE) && go build ./...

.PHONY: lib_core_compile
lib_core_compile: lib_core_build

.PHONY: lib_core_test
lib_core_test: ## run core tests (GO_RACE=1 adds the race detector, which CI turns on)
	cd $(CORE) && go test ./... $(GO_TEST_FLAGS)

.PHONY: lib_core_lint
lib_core_lint: ## run linters for core
	$(CORE)/adapter/index/migration-forward-only.sh --self-test
	cd $(CORE) && go vet ./...
	cd $(CORE) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

.PHONY: lib_core_vulncheck
lib_core_vulncheck: ## scan core dependencies for vulnerabilities
	cd $(CORE) && go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# ------------------------------- Lib: Platform --------------------------------
.PHONY: lib_platform_build
lib_platform_build: ## build the Go library of what this machine supplies to the core of a desktop process
	cd $(PLATFORM) && go build ./...

.PHONY: lib_platform_compile
lib_platform_compile: lib_platform_build

.PHONY: lib_platform_test
lib_platform_test: ## run platform tests
	cd $(PLATFORM) && go test ./... $(GO_TEST_FLAGS)

.PHONY: lib_platform_lint
lib_platform_lint: ## run linters for platform
	cd $(PLATFORM) && go vet ./...
	cd $(PLATFORM) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

# ----------------------------- Lib: Atomic File ------------------------------
.PHONY: lib_atomicfile_build
lib_atomicfile_build: ## build the Go library that replaces a file whole or not at all
	cd $(ATOMICFILE) && go build ./...

.PHONY: lib_atomicfile_compile
lib_atomicfile_compile: lib_atomicfile_build

.PHONY: lib_atomicfile_test
lib_atomicfile_test: ## run atomic file tests
	cd $(ATOMICFILE) && go test ./... $(GO_TEST_FLAGS)

.PHONY: lib_atomicfile_lint
lib_atomicfile_lint: ## run linters for atomic file
	cd $(ATOMICFILE) && go vet ./...
	cd $(ATOMICFILE) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

# -------------------------------- Lib: Notes ---------------------------------
.PHONY: lib_note_build
lib_note_build: ## build the Go library of what a note is and how it is written
	cd $(NOTE) && go build ./...

.PHONY: lib_note_compile
lib_note_compile: lib_note_build

.PHONY: lib_note_test
lib_note_test: ## run notes tests
	cd $(NOTE) && go test ./... $(GO_TEST_FLAGS)

.PHONY: lib_note_lint
lib_note_lint: ## run linters for notes
	cd $(NOTE) && go vet ./...
	cd $(NOTE) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

# ------------------------- Lib: Plugin Catalog --------------------------------
.PHONY: lib_plugin_catalog_build
lib_plugin_catalog_build: ## build the Go library of plugin manifests and the plugin catalog
	cd $(PLUGIN_CATALOG) && go build ./...

.PHONY: lib_plugin_catalog_compile
lib_plugin_catalog_compile: lib_plugin_catalog_build

.PHONY: lib_plugin_catalog_test
lib_plugin_catalog_test: ## run plugin catalog tests
	cd $(PLUGIN_CATALOG) && go test ./... $(GO_TEST_FLAGS)

.PHONY: lib_plugin_catalog_lint
lib_plugin_catalog_lint: ## run linters for the plugin catalog
	cd $(PLUGIN_CATALOG) && go vet ./...
	cd $(PLUGIN_CATALOG) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

# ------------------------------- Lib: Protocol --------------------------------
.PHONY: lib_protocol_generate protocol_gen
lib_protocol_generate: ## generate protocol and rerank message code and the lists of slots, when variables, shared commands, events and the words of a manifest
	cd $(PROTOCOL) && buf generate
	cd $(RERANK) && buf generate
	cd $(SYNC_PROTOCOL) && buf generate
	cd $(ACCOUNT_PROTOCOL) && buf generate
	node $(PROTOCOL)/tools/slots.mjs
	node $(PROTOCOL)/tools/when.mjs
	node $(PROTOCOL)/tools/commands.mjs
	node $(PROTOCOL)/tools/events.mjs
	node $(PROTOCOL)/tools/vocabulary.mjs

protocol_gen: lib_protocol_generate ## alias for lib_protocol_generate

.PHONY: lib_protocol_generate_check
lib_protocol_generate_check: lib_protocol_generate ## verify protocol schema is up to date
	git add -AN -- $(PROTOCOL)/gen $(PROTOCOL)/src $(RERANK)/rerank.pb.go $(RERANK)/src $(SYNC_PROTOCOL)/gen $(ACCOUNT_PROTOCOL)/gen libs/plugin/catalog/manifest/slots.go libs/plugin/sdk-ts/src/slots/slotNames.ts libs/plugin/catalog/when/variables.go libs/plugin/sdk-ts/src/slots/whenVariables.ts libs/plugin/catalog/manifest/shared_commands.go libs/plugin/sdk-go/command/shared_commands.go libs/plugin/sdk-ts/src/commands/sharedCommands.ts libs/plugin/catalog/manifest/events.go libs/plugin/sdk-go/host/events.go libs/plugin/catalog/manifest/vocabulary.go libs/core/client/src/vocabulary.ts libs/plugin/manager/src/vocabulary.ts
	git diff --exit-code -- $(PROTOCOL)/gen $(PROTOCOL)/src $(RERANK)/rerank.pb.go $(RERANK)/src $(SYNC_PROTOCOL)/gen $(ACCOUNT_PROTOCOL)/gen libs/plugin/catalog/manifest/slots.go libs/plugin/sdk-ts/src/slots/slotNames.ts libs/plugin/catalog/when/variables.go libs/plugin/sdk-ts/src/slots/whenVariables.ts libs/plugin/catalog/manifest/shared_commands.go libs/plugin/sdk-go/command/shared_commands.go libs/plugin/sdk-ts/src/commands/sharedCommands.ts libs/plugin/catalog/manifest/events.go libs/plugin/sdk-go/host/events.go libs/plugin/catalog/manifest/vocabulary.go libs/core/client/src/vocabulary.ts libs/plugin/manager/src/vocabulary.ts

.PHONY: lib_protocol_compile
lib_protocol_compile: ## compile protocol Go packages
	cd $(PROTOCOL) && go build ./...

.PHONY: lib_protocol_test
lib_protocol_test: lib_protocol_compile

.PHONY: lib_protocol_lint
lib_protocol_lint: ## lint protocol definitions
	cd $(PROTOCOL) && buf lint
	cd $(RERANK) && buf lint
	cd $(SYNC_PROTOCOL) && buf lint
	cd $(ACCOUNT_PROTOCOL) && buf lint
	cd $(PROTOCOL) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...

.PHONY: lib_protocol_vulncheck
lib_protocol_vulncheck: ## scan protocol dependencies for vulnerabilities
	cd $(PROTOCOL) && go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# ---------------------------------- Lib: UI -----------------------------------
.PHONY: lib_ui_components_build
lib_ui_components_build: ## build @numen/ui package (SKIP_UI_BUILD=1 leaves a build that an earlier step made)
	$(if $(SKIP_UI_BUILD),@echo "$(UI) is built",cd $(UI) && npm run build)

.PHONY: lib_ui_components_typecheck
lib_ui_components_typecheck: ## typecheck UI components
	cd $(UI) && npm run typecheck

.PHONY: lib_ui_components_compile
lib_ui_components_compile: lib_ui_components_typecheck lib_ui_components_build

.PHONY: lib_ui_components_test
lib_ui_components_test: lib_ui_components_build ## run UI unit tests
	cd $(UI) && npm run test:unit

.PHONY: lib_ui_components_stories
lib_ui_components_stories: ## draw the stories of the UI components, one engine at a time
	cd $(UI) && npm run test:stories

.PHONY: lib_ui_components_lint
lib_ui_components_lint: ## lint UI components
	cd $(UI) && npm run lint
	cd $(UI) && npm run typecheck

.PHONY: lib_ui_components_knip
lib_ui_components_knip: ## check dead code and unused dependencies with knip
	npx knip --workspace $(UI)

# --------------------------------- Lib: Shell ---------------------------------
.PHONY: lib_workbench_build
lib_workbench_build: lib_ui_components_build ## build @numen/workbench package
	cd $(WORKBENCH) && npm run build

.PHONY: lib_workbench_typecheck
lib_workbench_typecheck: lib_ui_components_build ## typecheck the shell package
	cd $(WORKBENCH) && npm run typecheck

.PHONY: lib_workbench_compile
lib_workbench_compile: lib_workbench_typecheck lib_workbench_build

.PHONY: lib_workbench_test
lib_workbench_test: lib_ui_components_build ## run shell unit tests
	cd $(WORKBENCH) && npm run test:unit

.PHONY: lib_workbench_stories
lib_workbench_stories: lib_ui_components_build ## draw the stories of the shell, one engine at a time
	cd $(WORKBENCH) && npm run test:stories

.PHONY: lib_workbench_lint
lib_workbench_lint: lib_ui_components_build ## lint the shell package
	cd $(WORKBENCH) && npm run lint && npm run typecheck

.PHONY: lib_workbench_knip
lib_workbench_knip: ## check dead code and unused dependencies of the shell with knip
	npx knip --workspace $(WORKBENCH)

# ------------------------------ Lib: Phone UI -------------------------------
.PHONY: lib_mobile_ui_build
lib_mobile_ui_build: lib_ui_components_build ## build @numen/mobile-ui package
	cd $(PHONE_UI) && npm run build

.PHONY: lib_mobile_ui_typecheck
lib_mobile_ui_typecheck: lib_ui_components_build ## typecheck the phone components
	cd $(PHONE_UI) && npm run typecheck

.PHONY: lib_mobile_ui_compile
lib_mobile_ui_compile: lib_mobile_ui_typecheck lib_mobile_ui_build

.PHONY: lib_mobile_ui_test
lib_mobile_ui_test: lib_ui_components_build ## run the unit tests of the phone components
	cd $(PHONE_UI) && npm run test:unit

.PHONY: lib_mobile_ui_stories
lib_mobile_ui_stories: lib_ui_components_build ## draw the stories of the phone components, one engine at a time
	cd $(PHONE_UI) && npm run test:stories

.PHONY: lib_mobile_ui_lint
lib_mobile_ui_lint: lib_ui_components_build ## lint the phone components
	cd $(PHONE_UI) && npm run lint && npm run typecheck

.PHONY: lib_mobile_ui_knip
lib_mobile_ui_knip: ## check dead code and unused dependencies of the phone components with knip
	npx knip --workspace $(PHONE_UI)

# --------------------------------- Lib: Result --------------------------------
.PHONY: lib_result_typecheck
lib_result_typecheck: ## typecheck the result package
	cd $(RESULT) && npm run typecheck

.PHONY: lib_result_compile
lib_result_compile: lib_result_typecheck

.PHONY: lib_result_test
lib_result_test: ## run result tests
	cd $(RESULT) && npm test

.PHONY: lib_result_lint
lib_result_lint: ## lint the result package
	cd $(RESULT) && npm run lint && npm run typecheck

.PHONY: lib_result_knip
lib_result_knip: ## check dead code and unused dependencies of the result package with knip
	npx knip --workspace $(RESULT)

# ------------------------------ Lib: Core Client ------------------------------
.PHONY: lib_core_client_typecheck
lib_core_client_typecheck: ## typecheck the core-client package
	cd $(CORE_CLIENT) && npm run typecheck

.PHONY: lib_core_client_compile
lib_core_client_compile: lib_core_client_typecheck

.PHONY: lib_core_client_test
lib_core_client_test: ## run core-client tests
	cd $(CORE_CLIENT) && npm test

.PHONY: lib_core_client_lint
lib_core_client_lint: ## lint the core-client package
	cd $(CORE_CLIENT) && npm run lint && npm run typecheck

.PHONY: lib_core_client_knip
lib_core_client_knip: ## check dead code and unused dependencies of the core client with knip
	npx knip --workspace $(CORE_CLIENT)

# ------------------------------ Lib: Plugin Host ------------------------------
.PHONY: lib_plugin_host_typecheck
lib_plugin_host_typecheck: ## typecheck the plugin-host package
	cd $(PLUGIN_HOST) && npm run typecheck

.PHONY: lib_plugin_host_compile
lib_plugin_host_compile: lib_plugin_host_typecheck

.PHONY: lib_plugin_host_test
lib_plugin_host_test: ## run plugin-host tests
	cd $(PLUGIN_HOST) && npm test

.PHONY: lib_plugin_host_lint
lib_plugin_host_lint: ## lint the plugin-host package
	cd $(PLUGIN_HOST) && npm run lint && npm run typecheck

# ----------------------------- Lib: Plugin Manager ----------------------------
.PHONY: lib_plugin_manager_typecheck
lib_plugin_manager_typecheck: lib_ui_components_build ## typecheck the plugin-manager package
	cd $(PLUGIN_MANAGER) && npm run typecheck

.PHONY: lib_plugin_manager_compile
lib_plugin_manager_compile: lib_plugin_manager_typecheck

.PHONY: lib_plugin_manager_test
lib_plugin_manager_test: lib_ui_components_build ## run plugin-manager tests
	cd $(PLUGIN_MANAGER) && npm test

.PHONY: lib_plugin_manager_lint
lib_plugin_manager_lint: lib_ui_components_build ## lint the plugin-manager package
	cd $(PLUGIN_MANAGER) && npm run lint && npm run typecheck

.PHONY: lib_plugin_manager_knip
lib_plugin_manager_knip: ## check dead code and unused dependencies of the plugin manager with knip
	npx knip --workspace $(PLUGIN_MANAGER)

# ------------------------------ Lib: Plugin SDK -------------------------------
.PHONY: lib_plugin_sdk_typecheck
lib_plugin_sdk_typecheck: ## typecheck plugin-sdk package
	cd $(PLUGIN_SDK) && npm run typecheck

.PHONY: lib_plugin_sdk_compile
lib_plugin_sdk_compile: lib_plugin_sdk_typecheck

.PHONY: lib_plugin_sdk_test
lib_plugin_sdk_test: ## run plugin-sdk unit tests
	cd $(PLUGIN_SDK) && npm test

.PHONY: lib_plugin_sdk_lint
lib_plugin_sdk_lint: lib_plugin_sdk_typecheck
 
# ---------------------------- Lib: Plugin SDK Go ------------------------------
.PHONY: lib_plugin_sdk_go_build
lib_plugin_sdk_go_build: ## build plugin/sdk-go Go library
	for m in $(PLUGIN_SDK_GO_MODULES); do (cd $$m && go build ./...) || exit 1; done

.PHONY: lib_plugin_sdk_go_compile
lib_plugin_sdk_go_compile: lib_plugin_sdk_go_build

.PHONY: lib_plugin_sdk_go_test
lib_plugin_sdk_go_test: ## run plugin/sdk-go tests
	for m in $(PLUGIN_SDK_GO_MODULES); do (cd $$m && go test ./... $(GO_TEST_FLAGS)) || exit 1; done

.PHONY: lib_plugin_sdk_go_lint
lib_plugin_sdk_go_lint: ## run linters for plugin/sdk-go
	for m in $(PLUGIN_SDK_GO_MODULES); do (cd $$m && go vet ./... && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/$(PLUGIN_SDK_GO)/.golangci-structure.yml ./... && debug_packages=$$(grep -rlE --include='*.go' '^//go:build .*numen_debug' . | sed 's|/[^/]*$$||' | sort -u) && if [ -n "$$debug_packages" ]; then go vet -tags numen_debug ./... && golangci-lint run --build-tags numen_debug $$debug_packages; fi) || exit 1; done

# ------------------------------ Lib: Shared Go -------------------------------
.PHONY: lib_shared_go_build
lib_shared_go_build: ## build the Go libraries under libs/shared that plugins import
	for m in $(SHARED_GO_MODULES); do (cd $$m && go build ./...) || exit 1; done

.PHONY: lib_shared_go_compile
lib_shared_go_compile: lib_shared_go_build

.PHONY: lib_shared_go_test
lib_shared_go_test: ## run the tests of libs/shared (NUMEN_TEST_MODELS adds the tokenizer parity test, SKIP_MODULES leaves modules out)
	for m in $(filter-out $(SKIP_MODULES),$(SHARED_GO_MODULES)); do (cd $$m && go test ./... $(GO_TEST_FLAGS)) || exit 1; done

.PHONY: lib_shared_go_lint
lib_shared_go_lint: ## run linters for libs/shared
	for m in $(SHARED_GO_MODULES); do (cd $$m && go vet ./... && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...) || exit 1; done

# -------------------------------- App: Desktop --------------------------------
BUILD_TAGS ?=
TAGS_FLAG :=
ifneq ($(BUILD_TAGS),)
TAGS_FLAG := -tags $(BUILD_TAGS)
endif

ifeq ($(shell uname -s),Darwin)
# A plugin folder goes into the application whole. These are what it holds only for development: the
# sources of the backend and the frontend, their tests and configuration, and the archive that
# plugins_package writes into dist. The README and the screenshots stay: the About tab of the plugin draws them.
PLUGIN_BUNDLE_EXCLUDES := $(foreach pattern,node_modules backend native 'library/android_*' 'library/ios*' scripts frontend testdata coverage '*.go' go.mod go.sum Makefile package.json package-lock.json tsconfig.json 'vite.config.*' 'vitest.config.*' 'eslint.config.*' '.golangci*.yml' 'dist/*.zip',--exclude $(pattern))
define bundle
	rm -rf "$(1).app"
	mkdir -p "$(1).app/Contents/MacOS" "$(1).app/Contents/Resources/plugins"
	mv $(2) "$(1).app/Contents/MacOS/$(2)"
	cp $(DESKTOP)/build/darwin/$(3) "$(1).app/Contents/Info.plist"
	cp $(DESKTOP)/build/darwin/$(4) "$(1).app/Contents/Resources/$(4)"
	if [ -d "$(DESKTOP)/build/darwin/$(2)" ]; then cp -R "$(DESKTOP)/build/darwin/$(2)/"*.lproj "$(1).app/Contents/Resources/"; fi
	for name in $$(node $(PLUGIN_BUNDLE)/select.mjs --target $(5)); do \
		mkdir -p "$(1).app/Contents/Resources/plugins/$$name"; \
		tar -C "$(PLUGINS)/$$name" -cf - $(PLUGIN_BUNDLE_EXCLUDES) . | tar -C "$(1).app/Contents/Resources/plugins/$$name" -xf -; \
		for bin in "$(1).app/Contents/Resources/plugins/$$name/bin/"*; do \
			if [ -f "$$bin" ] && [ -x "$$bin" ]; then \
				codesign --force -s - "$$bin"; \
			fi; \
		done; \
	done
	cp $(PLUGINS)/plugins-index.json "$(1).app/Contents/Resources/plugins/"
	node $(PLUGIN_VERSIONS)/stamp.mjs --plugins "$(1).app/Contents/Resources/plugins"
	node $(PLUGIN_BUNDLE)/select.mjs --target $(5) --verify "$(1).app/Contents/Resources/plugins"
	printf 'APPL????' > "$(1).app/Contents/PkgInfo"
	plutil -lint "$(1).app/Contents/Info.plist"
	codesign --force -s - "$(1).app"
endef
else
define bundle
endef
endif

.PHONY: app_desktop_notes_build
app_desktop_notes_build: lib_workbench_build
	cd $(DESKTOP)/notes/ui && npm run build

.PHONY: app_desktop_cards_build
app_desktop_cards_build: lib_workbench_build
	cd $(DESKTOP)/cards/ui && npm run build

.PHONY: app_desktop_build
app_desktop_build: interface plugins_build ## build desktop binary
	cd $(DESKTOP) && CGO_ENABLED=1 go build $(TAGS_FLAG) -o $(CURDIR)/numen-notes ./notes/cmd/numen-notes
	$(call bundle,Numen Notes,numen-notes,numen-notes-Info.plist,numen-notes.icns,desktop.notes)

.PHONY: app_desktop_pgo
app_desktop_pgo: ## refresh the desktop PGO profile from the benchmarks
	$(DESKTOP)/build/pgo.sh

.PHONY: app_desktop_pgo_check
app_desktop_pgo_check: ## fail when the desktop PGO profile names a local path
	$(DESKTOP)/build/pgo.sh --check

.PHONY: app_desktop_cards_bin
app_desktop_cards_bin: app_desktop_cards_build plugins_build ## build the desktop cards binary
	cd $(DESKTOP) && CGO_ENABLED=1 go build -o $(CURDIR)/numen-cards ./cards/cmd/numen-cards
	$(call bundle,Numen Cards,numen-cards,numen-cards-Info.plist,numen-cards.icns,desktop.cards)

.PHONY: app_desktop_compile
app_desktop_compile: lib_workbench_build ## compile desktop Go code and typecheck frontends
	cd $(DESKTOP) && go build ./...
	cd $(DESKTOP)/notes/ui && npm run typecheck
	cd $(DESKTOP)/cards/ui && npm run typecheck
	cd $(TESTS)/e2e/desktop && npm run lint
	$(MAKE) app_desktop_acceptance_lint

.PHONY: app_desktop_test
app_desktop_test: lib_workbench_build ## run desktop tests
	cd $(DESKTOP) && go test ./... $(GO_TEST_FLAGS)
	cd $(DESKTOP)/notes/ui && npm test
	cd $(DESKTOP)/cards/ui && npm test

.PHONY: app_desktop_stories
app_desktop_stories: lib_workbench_build ## draw the stories of the notes window, one engine at a time
	cd $(DESKTOP)/notes/ui && npm run test:stories

.PHONY: app_desktop_e2e
app_desktop_e2e: lib_workbench_build app_desktop_notes_build app_desktop_cards_build plugins_build_debug ## run desktop end-to-end tests
	cd $(DESKTOP) && go build -tags numen_debug -o numen-notes-debug ./notes/cmd/numen-notes
	cd $(DESKTOP) && go build -tags numen_debug -o numen-cards-debug ./cards/cmd/numen-cards
	cd $(TESTS)/e2e/desktop && npm test
	cd $(TESTS)/e2e/desktop && npm run test:flashcards

.PHONY: sync_stack_up
sync_stack_up: ## start the real sync server of the tests (tests/server), optionally with PROJECT=name
	bash $(TESTS)/server/stack.sh up "$(PROJECT)"

.PHONY: sync_stack_down
sync_stack_down: ## stop the real sync server of the tests and drop its data, optionally with PROJECT=name
	bash $(TESTS)/server/stack.sh down "$(PROJECT)"

.PHONY: sync_stack_fresh
sync_stack_fresh: ## recreate a stand empty after a full run: make sync_stack_fresh PROJECT=name [COMPOSE=file]
	@test -n "$(PROJECT)" || { echo "give the project to recreate: make sync_stack_fresh PROJECT=name [COMPOSE=file]" >&2; exit 2; }
	bash $(TESTS)/server/stack.sh fresh "$(PROJECT)" $(COMPOSE)

.PHONY: sync_stack_env
sync_stack_env: ## print the settings of the running stack: eval "$$(make -s sync_stack_env)", optionally with PROJECT=name
	@bash $(TESTS)/server/stack.sh env "$(PROJECT)"

.PHONY: fakeopenai
fakeopenai: ## build the fake OpenAI server the acceptance and end-to-end tests talk to
	mkdir -p plugins/connections-llm/bin
	cd plugins/connections-llm && go build -o bin/fakeopenai$(EXE) ./backend/cmd/fakeopenai

.PHONY: fakecompute
fakecompute: ## build the fake Compute server the end-to-end tests of Numen Compute talk to
	mkdir -p plugins/numen-compute/bin
	cd plugins/numen-compute && go build -o bin/fakecompute$(EXE) ./backend/cmd/fakecompute

.PHONY: app_desktop_acceptance
app_desktop_acceptance: lib_workbench_build app_desktop_notes_build app_desktop_cards_build plugins_build_debug ## run the acceptance scenarios
	cd $(DESKTOP) && go build -tags numen_debug -ldflags "-X 'github.com/jiva-studio/numen/apps/desktop/shell/version.version=1.0.0 (build 1000, commit acceptance)'" -o numen-notes-debug ./notes/cmd/numen-notes
	cd $(DESKTOP) && go build -tags numen_debug -o numen-cards-debug ./cards/cmd/numen-cards
	$(MAKE) fakeopenai
	cd $(TESTS)/acceptance/desktop && npm run acceptance:test

.PHONY: app_desktop_acceptance_live
app_desktop_acceptance_live: lib_workbench_build app_desktop_notes_build app_desktop_cards_build plugins_build ## run @live scenarios against deployed services (set NUMEN_ACCEPTANCE_TESTS_OPENROUTER_KEY for the real model)
	cd $(DESKTOP) && go build -tags numen_debug -ldflags "-X 'github.com/jiva-studio/numen/apps/desktop/shell/version.version=1.0.0 (build 1000, commit acceptance)'" -o numen-notes-debug ./notes/cmd/numen-notes
	cd $(DESKTOP) && go build -tags numen_debug -o numen-cards-debug ./cards/cmd/numen-cards
	cd $(TESTS)/acceptance/desktop && npm run acceptance:live

.PHONY: app_desktop_acceptance_lint
app_desktop_acceptance_lint: ## lint the acceptance scenarios, steps and driver
	cd $(TESTS)/acceptance/desktop && npm run acceptance:lint

.PHONY: app_desktop_lint
app_desktop_lint: ## lint desktop module
	cd $(DESKTOP) && go vet ./...
	cd $(DESKTOP) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...
	cd $(DESKTOP)/notes/ui && npm run lint
	cd $(DESKTOP)/notes/ui && npm run typecheck
	cd $(DESKTOP)/cards/ui && npm run lint
	cd $(DESKTOP)/cards/ui && npm run typecheck

.PHONY: app_desktop_vulncheck
app_desktop_vulncheck: ## scan desktop dependencies for vulnerabilities
	cd $(DESKTOP) && go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# -------------------------------- App: Mobile ---------------------------------
.PHONY: app_mobile_build
app_mobile_build: ## build mobile module
	cd $(MOBILE) && go build ./...

.PHONY: app_mobile_compile
app_mobile_compile: ## compile mobile module
	cd $(MOBILE) && go build ./...
	cd $(MOBILE)/ui && npm run typecheck

.PHONY: app_mobile_test
app_mobile_test: ## run mobile tests
	cd $(MOBILE) && go test ./... $(GO_TEST_FLAGS)
	cd $(MOBILE)/ui && npm test

.PHONY: app_mobile_lint
app_mobile_lint: ## lint mobile module
	cd $(MOBILE) && go vet ./...
	cd $(MOBILE) && golangci-lint run ./... && golangci-lint run -c $(CURDIR)/.golangci-structure.yml ./...
	cd $(MOBILE)/ui && npm run lint
	cd $(MOBILE)/ui && npm run typecheck

.PHONY: app_mobile_vulncheck
app_mobile_vulncheck: ## scan mobile dependencies for vulnerabilities
	cd $(MOBILE) && go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# --------------------------------- App: Docs ----------------------------------
.PHONY: app_docs_compile
app_docs_compile: ## typecheck docs module
	cd $(DOCS) && npm run typecheck

.PHONY: app_docs_lint
app_docs_lint: ## lint docs module
	cd $(DOCS) && npm run lint
	cd $(DOCS) && npm run manual:check
	cd $(DOCS) && npm run typecheck

# -------------------------------- App: Landing --------------------------------
.PHONY: app_landing_build
app_landing_build: ## build landing site
	cd $(LANDING) && npm run build

.PHONY: app_landing_shoot
app_landing_shoot: ## take landing screenshots
	cd $(LANDING) && npm run shoot

.PHONY: app_landing_compile
app_landing_compile: ## typecheck landing site
	cd $(LANDING) && npm run typecheck

.PHONY: app_landing_lint
app_landing_lint: ## lint landing site
	cd $(LANDING) && npm run lint
	cd $(LANDING) && npm run typecheck
	node tools/shoot/check.mjs

# -------------------------------- Tools & Meta --------------------------------
.PHONY: tool_icon_build
tool_icon_build: ## cut application icons
	cd $(ICON) && npm run build

.PHONY: tool_stories_check
tool_stories_check: ## verify story references
	cd $(STORIES) && npm run check

.PHONY: tool_commands_check
tool_commands_check: ## verify how plugin commands are read for the manual
	cd $(COMMANDS) && npm run check

.PHONY: tools_lint
tools_lint: ## lint the node scripts under tools/
	cd tools && ../node_modules/.bin/eslint .

.PHONY: plugin_versions_test
plugin_versions_test: ## test the plugin versions read from git
	node --test $(PLUGIN_VERSIONS)/version.test.mjs

.PHONY: checks
checks: ## run the registered checks of tools/checks (usage: make checks [TAGS=fast,ts|go] [EXCLUDE=slow] [ONLY=go/layers] [CHANGED=1] [LIST=1] [SELFTEST=1]; TAGS=? lists the tags)
	node $(CHECKS)/run.mjs $(CHECKS_ARGS)

.PHONY: checks_selftest
checks_selftest: ## run the planted-violation tests of the registered checks
	node $(CHECKS)/run.mjs --selftest $(CHECKS_ARGS)

.PHONY: check_dependencies
check_dependencies: ## run dependency-cruiser over the frontend sources: package boundaries, segment direction, import cycles
	node $(CHECKS)/run.mjs --only ts/dependency-graph

.PHONY: check_styles
check_styles: ## run stylelint over every stylesheet and component style: tokens, no colour literal, no var() fallback
	node $(CHECKS)/run.mjs --only ts/styles

# Dead code is judged across packages: the apps import the shell through its build, so it is built first.
.PHONY: check_quality
check_quality: lib_workbench_build ## validate code quality metrics (usage: make check_quality [check=<name>] [opts=...])
	node $(QUALITY)/check.mjs $(if $(check),--check=$(check),) $(opts)

.PHONY: check_knip
check_knip: lib_workbench_build ## check dead code and unused dependencies of every TS package and plugin with knip
	npx knip

.PHONY: lint_narrative
lint_narrative: ## reject narrative identifiers, test names, comments, documents and the strings a person reads across the repository
	node $(CHECKS)/run.mjs --selftest --only style/names
	node $(CHECKS)/run.mjs --only style/names

.PHONY: lint_comments
lint_comments: ## reject comments on fields and properties and doc comments on unexported functions (Go, TypeScript, Vue)
	node $(CHECKS)/run.mjs --selftest --only style/comments
	node $(CHECKS)/run.mjs --only style/comments


.PHONY: check_typecheck
check_typecheck: lib_workbench_build ## typecheck every frontend package and plugin with vue-tsc
	$(MAKE) typecheck_packages

# What check_typecheck does once the UI library is built, so the gate can build the library once.
.PHONY: typecheck_packages
typecheck_packages: typecheck_workspaces typecheck_plugins

.PHONY: typecheck_workspaces
typecheck_workspaces:
	npm run typecheck --workspaces --if-present

.PHONY: typecheck_plugins
typecheck_plugins:
	printf '%s\n' plugins/*/ | xargs -P $(JOBS) -I{} sh -c 'if [ -f "$$1/package.json" ] && grep -q "\"typecheck\"" "$$1/package.json"; then cd "$$1" && npm run typecheck; fi' _ {}

# The generated code and the UI library are made first, because every part reads them; the parts are
# independent and run $(JOBS) at a time.
.PHONY: check_gate
check_gate: lib_protocol_generate_check lib_workbench_build ## run every architectural check and the quality gates on changed files
	$(MAKE) -j $(JOBS) $(OUTPUT_SYNC) gate_parts

.PHONY: gate_parts
gate_parts: typecheck_workspaces typecheck_plugins lint_narrative lint_comments gate_layers gate_quality

.PHONY: gate_layers
gate_layers:
	node $(CHECKS)/run.mjs --tags structure --without-lint --without-go-tests

.PHONY: gate_quality
gate_quality:
	node $(QUALITY)/check.mjs --changed-only $(opts)

.PHONY: gate
gate: check_gate ## alias for check_gate

.PHONY: check_all
check_all: lib_workbench_build ## run full architectural and quality suites across all modules
	$(MAKE) -j $(JOBS) $(OUTPUT_SYNC) all_parts

.PHONY: all_parts
all_parts: gate_layers all_quality all_narrative lint_comments

.PHONY: all_quality
all_quality:
	node $(QUALITY)/check.mjs $(opts)

.PHONY: all_narrative
all_narrative:
	node $(CHECKS)/run.mjs --only style/names

