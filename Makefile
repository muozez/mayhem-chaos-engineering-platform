.PHONY: all build test clean install deploy

all: build test

build:
	go build -o bin/mayhem ./cmd/mayhem
	go build -o bin/controller ./cmd/controller

test:
	go test -v ./...

clean:
	rm -rf bin/

install:
	kubectl apply -f config/crd/bases/chaos_experiment.yaml

uninstall:
	kubectl delete -f config/crd/bases/chaos_experiment.yaml
