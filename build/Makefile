.PHONY: image base local fmt major minor patch dev push

TAG = latest
SDIR = src
BDIR = build
SOURCES = $(SDIR)/* $(SDIR)/**/*
LOCKDIR = $(BDIR)/.lockfiles
BASE_LOCK = $(LOCKDIR)/base_$(TAG).lock
IMAGE_LOCK = $(LOCKDIR)/operator_$(TAG).lock

VERSION_INC = 1
VERSION_INC_CMD = eo-semver inc -fmt "%s\n" -v $(VERSION_INC) -f
VERSION_GET_CMD = eo-semver get -fmt "%s\n" -f
VERSION_FILE = $(SDIR)/config/manifest.json

REG_ENDPOINT = registry.apps.eo4eu.eu/eo4eu/eo4eu-faas/faas-operator

image: $(IMAGE_LOCK)
base: $(BASE_LOCK)

$(BASE_LOCK): $(BDIR)/Dockerfile.base
	docker build -t $(REG_ENDPOINT)/base:$(TAG) \
				 -f $(BDIR)/Dockerfile.base .
	touch $@

$(IMAGE_LOCK): $(BASE_LOCK) $(BDIR)/Dockerfile $(SOURCES)
	docker build -t $(REG_ENDPOINT):$(TAG) \
			     --build-arg=BASE_IMAGE=$(REG_ENDPOINT)/base:$(TAG) \
				 -f $(BDIR)/Dockerfile.local .
	touch $@

major:
	@$(VERSION_INC_CMD) $(VERSION_FILE) -p 0

minor:
	@$(VERSION_INC_CMD) $(VERSION_FILE) -p 1

patch:
	@$(VERSION_INC_CMD) $(VERSION_FILE) -p 2

dev:
	@$(VERSION_INC_CMD) $(VERSION_FILE) -p dev

ver:
	@$(VERSION_GET_CMD) $(VERSION_FILE)

push:
	docker push $(REG_ENDPOINT):$(TAG)

# Commands for building the executable locally
GO = go
GO_MOD_NAME = eo4eu.eu/faas-operator
GO_ENV_VARS = CGO_ENABLED=1
GO_FLAGS = -tags "linux" -ldflags "-w -s -buildid=" -trimpath 
EXEDIR = bin
LOCAL_EXE = $(EXEDIR)/faas-operator

$(LOCAL_EXE): $(SOURCES)
	env $(GO_ENV_VARS) $(GO) build -o $@ $(GO_FLAGS) $(SDIR)/main.go

local: $(LOCAL_EXE)

fmt:
	$(GO) fmt $(GO_MOD_NAME)/src/...

clean:
	rm $(EXEDIR)/*
	rm $(LOCKDIR)/*
