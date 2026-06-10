SHELL := /bin/bash
ROOT := $(CURDIR)

.PHONY: setup dev broker plugin lint test test-go test-plugin test-race copy-examples validate-runbooks check-template-conventions broker-image broker-image-local helm-lint helm-template helm-test kind-create kind-load-image kind-install kind-demo e2e clean-kind

setup:
	./scripts/bootstrap-dev.sh

dev: copy-examples
	$(MAKE) -j2 broker plugin

broker:
	cd broker && go run ./cmd/server

plugin:
	cd openclaw-plugin && npm run dev

lint:
	cd broker && test -z "$$(gofmt -l $$(find . -name '*.go'))" && go vet ./...
	cd openclaw-plugin && npm run lint

test: test-go test-plugin
	./scripts/test-copy-examples.sh
	./scripts/validate-runbooks.sh
	./scripts/check-template-conventions.sh

test-go:
	cd broker && go test ./...

test-plugin:
	cd openclaw-plugin && npm test

test-race:
	cd broker && go test -race ./...

copy-examples:
	./scripts/copy-examples.sh

validate-runbooks:
	./scripts/validate-runbooks.sh

check-template-conventions:
	./scripts/check-template-conventions.sh

broker-image:
	docker build -f broker/Dockerfile -t ghcr.io/sivagirish81/teleclaw-broker:0.1.0 .

broker-image-local:
	docker build -f broker/Dockerfile -t teleclaw-broker:dev .

helm-lint:
	helm lint charts/teleclaw

helm-template:
	helm template teleclaw charts/teleclaw

helm-test:
	./scripts/helm-smoke-test.sh

kind-create:
	kind create cluster --name teleclaw --config examples/kind/cluster.yaml

kind-load-image: broker-image-local
	kind load docker-image teleclaw-broker:dev --name teleclaw

kind-install:
	helm upgrade --install teleclaw charts/teleclaw --namespace teleclaw-system --create-namespace -f examples/kind/values.yaml

kind-demo:
	./scripts/kind-demo.sh

e2e:
	./scripts/e2e-diagnose.sh

clean-kind:
	./scripts/kind-demo.sh cleanup
