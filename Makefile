.PHONY: all build test clean install deploy

all: build test

build:
	cd internal/dashboard/web && npm run build
	go build -o bin/mayhem ./cmd/mayhem
	go build -o bin/controller ./cmd/controller

test:
	go test -v ./...

clean:
	rm -rf bin/

install:
	kubectl apply -f config/crd/bases/mayhem.sh_chaosexperiments.yaml
	kubectl apply -f config/crd/bases/mayhem.sh_chaostemplates.yaml
	kubectl apply -f config/crd/bases/mayhem.sh_chaosschedules.yaml
	kubectl apply -f config/crd/bases/mayhem.sh_chaospolicies.yaml

uninstall:
	kubectl delete -f config/crd/bases/mayhem.sh_chaosexperiments.yaml
	kubectl delete -f config/crd/bases/mayhem.sh_chaostemplates.yaml
	kubectl delete -f config/crd/bases/mayhem.sh_chaosschedules.yaml
	kubectl delete -f config/crd/bases/mayhem.sh_chaospolicies.yaml


