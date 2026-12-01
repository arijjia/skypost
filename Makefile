# Генерация кода из proto/ и проверки.
#
# Системный protoc не нужен: компилятор берётся из grpcio-tools (группа
# зависимостей proto модуля зрения), плагины Go ставятся в bin/.

PROTOC_GEN_GO_VERSION      := v1.36.11
PROTOC_GEN_GO_GRPC_VERSION := v1.6.2
PROTOS := $(wildcard proto/skypost/v1/*.proto)
BIN := $(CURDIR)/bin

.PHONY: proto test cover test-env test-env-down up down vision-test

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

# Покрытие со всеми интеграционными тестами: поднимает PostgreSQL и Kafka
# в Docker, считает покрытие (порог 85%), базы оставляет для повторов;
# make test-env-down — остановить.
TEST_ENV := SKYPOST_TEST_PG=postgres://postgres:postgres@127.0.0.1:55432/postgres SKYPOST_TEST_KAFKA=localhost:59092

test-env:
	docker compose -f deploy/docker-compose.test.yml up -d --wait

test-env-down:
	docker compose -f deploy/docker-compose.test.yml down -v

cover: test-env
	$(TEST_ENV) ./scripts/cover.sh 85

up:
	docker compose -f deploy/docker-compose.yml up -d --build

down:
	docker compose -f deploy/docker-compose.yml down -v

vision-test:
	cd vision && uv run pytest --cov=skypost_vision
