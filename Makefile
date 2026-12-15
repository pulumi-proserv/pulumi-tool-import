# Development entrypoints for pulumi-tool-import.
#
# Common targets:
#   make build     - compile the CLI
#   make test      - run the Go test suite
#   make test-e2e  - run the end-to-end tests (needs ESC credentials; see below)
#   make test-e2e-remote - only the remote-state tests
#   make lint      - run golangci-lint
#   make fmt       - format the tree (gofmt)
#   make tidy      - go mod tidy
#   make check     - fmt-check + vet + lint + import-id-formats-check (what CI
#                    enforces, minus the integration tests). vet and lint each
#                    also cover the "e2e"-tagged build, which is otherwise
#                    invisible to every target and CI job.
#   make update-import-id-formats - regenerate the import-ID composition table
#                    from terraform-provider-aws (needs network)
#   make import-id-formats-check  - fail if that table is stale (needs network)

GO      ?= go
BINARY  ?= pulumi-tool-import
PKG     ?= ./...
E2E_TIMEOUT ?= 40m
E2E_PARALLEL ?= 6
# "go test" -run and -skip patterns for test-e2e; CI uses them to split the
# suite across jobs. Empty runs everything.
E2E_RUN ?=
E2E_SKIP ?=
CATALOG_MODULES := importids/catalog importids/aws/v6 importids/aws/v7 importids/azure/v6
AWS_CATALOG_MAJORS ?= 6 7

.PHONY: all build test test-e2e test-e2e-remote lint lint-e2e fmt fmt-check vet vet-e2e tidy check clean \
	update-import-id-formats import-id-formats-check update-azure-import-id-formats update-azure-import-diff-fields update-azure-native-spec-fields update-azure-native-azurerm-fields update-azure-arm-ids merge-azure-native-write-results test-catalogs vet-catalogs lint-catalogs lint-module \
	verify-archive-policy verify-archive-policy-mutations

all: build

verify-archive-policy:
	python3 scripts/verify_archive_policy.py

verify-archive-policy-mutations:
	python3 scripts/verify_archive_policy.py --mutations

build:
	$(GO) build -o bin/$(BINARY) .

test: test-catalogs
	$(GO) test $(PKG)

test-catalogs:
	@for module in $(CATALOG_MODULES); do GOWORK=off $(GO) -C $$module test ./... || exit $$?; done

vet-catalogs:
	@for module in $(CATALOG_MODULES); do GOWORK=off $(GO) -C $$module vet ./... || exit $$?; done

lint-catalogs:
	@for module in $(CATALOG_MODULES); do \
	    $(MAKE) --no-print-directory -C $$module -f $(CURDIR)/Makefile lint-module || exit $$?; done

lint-module:
	GOWORK=off golangci-lint run

# test-e2e creates and destroys real AWS infrastructure (IoT certificates and
# policy attachments, an IAM group membership, a VPC Lattice target group) to
# prove non-importable resources go from
# "create" to "same" across "patch-state tf --non-importable" — see
# test/e2e/e2e_test.go for what it proves and why "pulumi refresh" cannot be
# used for this.
#
# Runs the AWS end-to-end test for state injection. It creates real
# infrastructure, so it is not part of "make test" and is tagged "e2e".
#
# This target deliberately knows nothing about credentials: supply AWS
# credentials in the environment however you normally do, and wrap the
# invocation if you use a credential broker. With Pulumi ESC, for example:
#
#   esc run <your-aws-environment> -- env -u AWS_PROFILE make test-e2e
#
# Two things that commonly trip this up:
#   - "env -u AWS_PROFILE" is needed if your shell exports AWS_PROFILE, since
#     it shadows brokered credentials.
#   - "esc run" needs a Pulumi Cloud login; it reads the stored login rather
#     than PULUMI_ACCESS_TOKEN or PULUMI_BACKEND_URL, so a file:// login fails
#     with "does not support Pulumi ESC".
#
# The test skips cleanly when credentials are absent, always destroys what it
# creates, and logs the account it is using. Choosing the right account is
# yours to get right.
test-e2e:
	# -count=1 defeats the test cache. Without it, a second invocation with an
	# unchanged tree replays the previous run's stored output and prints
	# "ok ... (cached)" without touching AWS at all — a stale pass that reads
	# exactly like a fresh one, for a test whose entire purpose is to exercise
	# real infrastructure.
	# -parallel caps concurrent subtests so AWS and Pulumi API calls stay
	# under throttling limits.
	$(GO) test -count=1 -tags e2e ./test/e2e/ -v -parallel $(E2E_PARALLEL) -timeout $(E2E_TIMEOUT) \
		$(if $(E2E_RUN),-run '$(E2E_RUN)') $(if $(E2E_SKIP),-skip '$(E2E_SKIP)')

test-e2e-remote:
	$(GO) test -count=1 -tags e2e ./test/e2e/ -run TestRemoteState -v -timeout 10m

lint: lint-e2e lint-catalogs
	golangci-lint run

# The e2e files are behind "//go:build e2e", so the untagged run above does not
# see them at all -- 2,500+ lines that were never linted, vetted or even
# type-checked by any target or CI job. That is not hypothetical: two real bugs
# lived in test/e2e/orphan_check.go (an ordering error that disabled the whole
# AWS-side orphan sweep on the success path, and an error-code match that could
# never fire for IAM), and neither the offline suite nor a green e2e run could
# surface them. Linting the tagged build costs seconds and needs no AWS.
lint-e2e:
	golangci-lint run --build-tags e2e ./test/e2e/...
	golangci-lint run --build-tags deltasweep ./pkg/...
	golangci-lint run --build-tags providerload ./pkg/tfprovider/... ./pkg/bridgedproviders/...

# gofmt the whole tree in place.
fmt:
	gofmt -w .

# Fail if any file is not gofmt-clean (used by CI).
fmt-check:
	@unformatted="$$(gofmt -l . | grep -v -E '^(docs)/' || true)"; \
	if [ -n "$$unformatted" ]; then \
		echo "The following files are not gofmt-clean:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

vet: vet-e2e vet-catalogs
	$(GO) vet $(PKG)

# Type-check and vet the e2e build. "go vet" fully type-checks, so this is what
# catches a compile error in a tagged file before someone spends ~16 minutes and
# real AWS spend discovering it. See lint-e2e for why this is separate.
vet-e2e:
	$(GO) vet -tags e2e ./test/e2e/...
	$(GO) vet -tags deltasweep ./pkg/...
	$(GO) vet -tags providerload ./pkg/tfprovider/... ./pkg/bridgedproviders/...

tidy:
	$(GO) mod tidy
	@for module in $(CATALOG_MODULES); do GOWORK=off $(GO) -C $$module mod tidy || exit $$?; done

# Each Pulumi major pins its upstream revision and verified helper hashes in source.json.
update-import-id-formats:
	@for major in $(AWS_CATALOG_MAJORS); do \
	    $(GO) run ./internal/tools/importidscrape --source importids/aws/v$$major/source.json \
	        --out importids/aws/v$$major/formats.json || exit $$?; done

# Re-scrape both exact source pins without rewriting the committed artifacts.
import-id-formats-check:
	@for major in $(AWS_CATALOG_MAJORS); do \
	    $(GO) run ./internal/tools/importidscrape --source importids/aws/v$$major/source.json \
	        --out importids/aws/v$$major/formats.json --check || exit $$?; done

# azurerm tables are generated from a local checkout at the source pin:
#   git clone --depth 1 --branch v4.81.0 https://github.com/hashicorp/terraform-provider-azurerm <dir>
#   make update-azure-import-id-formats AZURERM_CHECKOUT=<dir>
update-azure-import-id-formats:
	@test -n "$(AZURERM_CHECKOUT)" || { echo "set AZURERM_CHECKOUT"; exit 1; }
	$(GO) run ./internal/tools/azurermimportids --source importids/azure/v6/source.json \
	    --out importids/azure/v6/formats.json --checkout $(AZURERM_CHECKOUT)

# The azure field data also needs pulumi-azure at the pinned tag, for its
# bridge-metadata.json and schema.json:
#   git clone --depth 1 --branch v6.40.2 https://github.com/pulumi/pulumi-azure <dir>
#   make update-azure-import-diff-fields AZURERM_CHECKOUT=<dir> PULUMI_AZURE_CHECKOUT=<dir>
update-azure-import-diff-fields:
	@test -n "$(AZURERM_CHECKOUT)" -a -n "$(PULUMI_AZURE_CHECKOUT)" || { echo "set AZURERM_CHECKOUT and PULUMI_AZURE_CHECKOUT"; exit 1; }
	$(GO) run ./internal/tools/azurermfields --source importids/azure/v6/source.json \
	    --checkout $(AZURERM_CHECKOUT) --pulumi-azure $(PULUMI_AZURE_CHECKOUT) \
	    --excluded docs/azure-import-diff-fields-excluded.json

# azure-native spec classes are generated from the Azure REST API specs at the
# azure-rest-api-specs submodule pin of the azure-native release, using the
# metadata of the installed plugin (pulumi plugin install resource azure-native <v>).
# Either a local checkout at that pin:
#   make update-azure-native-spec-fields AZURE_SPECS=<dir>
# or a sparse clone of the pin into AZURE_SPECS_WORK:
#   make update-azure-native-spec-fields AZURE_SPECS_WORK=<dir>
AZURE_NATIVE_VERSION ?= 3.27.0
AZURE_SPECS_REF ?= 32dc345ab71d7f32bdb937cdf0031043e74b44c8
update-azure-native-spec-fields:
	@test -n "$(AZURE_SPECS)$(AZURE_SPECS_WORK)" || { echo "set AZURE_SPECS or AZURE_SPECS_WORK"; exit 1; }
	$(GO) run ./internal/tools/azurenativespec --version $(AZURE_NATIVE_VERSION) \
	    $(if $(AZURE_SPECS),--specs $(AZURE_SPECS) --revision $(AZURE_SPECS_REF),--specs-ref $(AZURE_SPECS_REF) --work $(AZURE_SPECS_WORK))

# What a pulumi-azure import records, for the azure-native types the built-in
# spec classes cover, from the azurerm and pulumi-azure checkouts pinned in
# importids/azure/v6/source.json (see update-azure-import-diff-fields):
#   make update-azure-native-azurerm-fields AZURERM_CHECKOUT=<dir> PULUMI_AZURE_CHECKOUT=<dir>
# AZURERM_FIELDS_CHECK=1 compares instead of writing.
update-azure-native-azurerm-fields:
	@test -n "$(AZURERM_CHECKOUT)" -a -n "$(PULUMI_AZURE_CHECKOUT)" || { echo "set AZURERM_CHECKOUT and PULUMI_AZURE_CHECKOUT"; exit 1; }
	$(GO) run ./internal/tools/azurermevidence --generate --azurerm $(AZURERM_CHECKOUT) --pulumi-azure $(PULUMI_AZURE_CHECKOUT) \
	    --source importids/azure/v6/source.json --azure-native-version $(AZURE_NATIVE_VERSION) \
	    $(if $(AZURERM_FIELDS_CHECK),--check)

# pulumi-azure ARM ID templates for resolve import-file, from the azurerm and
# pulumi-azure checkouts pinned in importids/azure/v6/source.json (see
# update-azure-import-diff-fields):
#   make update-azure-arm-ids AZURERM_CHECKOUT=<dir> PULUMI_AZURE_CHECKOUT=<dir>
# AZURE_ARM_IDS_CHECK=1 compares instead of writing.
update-azure-arm-ids:
	@test -n "$(AZURERM_CHECKOUT)" -a -n "$(PULUMI_AZURE_CHECKOUT)" || { echo "set AZURERM_CHECKOUT and PULUMI_AZURE_CHECKOUT"; exit 1; }
	$(GO) run ./internal/tools/azurearmids --azurerm $(AZURERM_CHECKOUT) --pulumi-azure $(PULUMI_AZURE_CHECKOUT) \
	    --source importids/azure/v6/source.json $(if $(AZURE_ARM_IDS_CHECK),--check)

# Write-test results (one JSON file per fixture from the azure-native write
# test) are merged into the built-in field data:
#   make merge-azure-native-write-results RESULTS="<dir>/*.json"
merge-azure-native-write-results:
	@test -n "$(RESULTS)" || { echo "set RESULTS"; exit 1; }
	$(GO) run ./internal/tools/fielddata merge $(foreach f,$(wildcard $(RESULTS)),--from $(f))

check: fmt-check vet lint import-id-formats-check

clean:
	rm -rf bin dist
