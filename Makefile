# Генерация кода из proto/ и проверки.
#
# Системный protoc не нужен: компилятор берётся из grpcio-tools (группа
# зависимостей proto модуля зрения), плагины Go ставятся в bin/.

PROTOC_GEN_GO_VERSION      := v1.36.11
PROTOC_GEN_GO_GRPC_VERSION := v1.6.2
PROTOS := $(wildcard proto/skypost/v1/*.proto)
BIN := $(CURDIR)/bin

.PHONY: proto test cover vision-test

$(BIN)/protoc-gen-go:
	GOBIN=$(BIN) go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)

$(BIN)/protoc-gen-go-grpc:
	GOBIN=$(BIN) go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

proto: $(BIN)/protoc-gen-go $(BIN)/protoc-gen-go-grpc
	rm -rf gen vision/src/skypost
	mkdir -p gen vision/src/skypost
	cd vision && uv run --group proto python -m grpc_tools.protoc -I../proto \
		--plugin=protoc-gen-go=$(BIN)/protoc-gen-go \
		--plugin=protoc-gen-go-grpc=$(BIN)/protoc-gen-go-grpc \
		--go_out=../gen --go_opt=module=github.com/arijjia/skypost/gen \
		--go-grpc_out=../gen --go-grpc_opt=module=github.com/arijjia/skypost/gen \
		--python_out=src --pyi_out=src --grpc_python_out=src \
		$(PROTOS:proto/%=../proto/%)
	touch vision/src/skypost/__init__.py vision/src/skypost/v1/__init__.py

test:
	go test ./...

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -1

vision-test:
	cd vision && uv run pytest --cov=skypost_vision
