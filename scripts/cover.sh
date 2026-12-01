#!/bin/sh
# Суммарное покрытие Go-кода тестами (сгенерированный код gen/ не считается).
# Интеграционные тесты включаются переменными SKYPOST_TEST_PG и
# SKYPOST_TEST_KAFKA; без них они пропускаются и покрытие ниже.
# Порог задаётся первым аргументом (по умолчанию 85).
set -eu
cd "$(dirname "$0")/.."
threshold=${1:-85}
pkgs=$(go list ./... | grep -v /gen/ | paste -sd, -)
go test -coverpkg="$pkgs" -coverprofile=coverage.out ./...
total=$(go tool cover -func=coverage.out | awk '/^total:/ {sub("%", "", $3); print $3}')
echo "покрытие: ${total}% (порог ${threshold}%)"
awk -v t="$total" -v th="$threshold" 'BEGIN { exit (t + 0 >= th + 0) ? 0 : 1 }' || { echo "ниже порога"; exit 1; }
